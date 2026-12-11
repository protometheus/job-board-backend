// Package httpapi is the HTTP adapter: it validates requests, calls the use
// cases and presents their results as JSON. It contains no business rules.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/protometheus/job-board-backend/internal/domain"
	"github.com/protometheus/job-board-backend/internal/usecase"
)

// BoardSearcher is what the HTTP layer needs from the search use case.
type BoardSearcher interface {
	Boards() []domain.Board
	Search(ctx context.Context, p usecase.SearchParams) (usecase.SearchPage, error)
	ClearCache(ctx context.Context) (int, error)
}

// Deps configures the handler.
type Deps struct {
	Search         BoardSearcher
	Status         StatusReporter // optional; enables GET /api/status
	Resumes        ResumeManager  // optional; enables /api/resume
	Reviews        ReviewManager  // optional; enables POST /api/resume/review (with Resumes)
	AllowedHosts   []string       // e.g. "127.0.0.1:8080"
	AllowedOrigins []string       // the web app's origins, e.g. "http://127.0.0.1:3000"
	Log            *slog.Logger
}

const maxBodyBytes = 10 << 10

// NewHandler builds the HTTP API.
func NewHandler(d Deps) http.Handler {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	h := &handler{search: d.Search, statusReporter: d.Status, resumes: d.Resumes, reviews: d.Reviews, log: d.Log}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/boards", h.listBoards)
	mux.HandleFunc("GET /api/boards/search", h.searchBoards)
	mux.HandleFunc("POST /api/cache/clear", h.clearCache)
	mux.HandleFunc("GET /api/titles", h.listTitles)
	if d.Status != nil {
		mux.HandleFunc("GET /api/status", h.status)
		registerStatusPage(mux)
	}
	if d.Resumes != nil {
		registerResumeRoutes(mux, h)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, http.StatusNotFound, "Not found") })

	return recoverer(d.Log, securityHeaders(localOnly(lowerSet(d.AllowedHosts), lowerSet(d.AllowedOrigins), mux)))
}

type handler struct {
	search         BoardSearcher
	statusReporter StatusReporter
	resumes        ResumeManager
	reviews        ReviewManager
	log            *slog.Logger
}

func (h *handler) listBoards(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"boards": h.search.Boards()})
}

var pagePattern = regexp.MustCompile(`^[1-9][0-9]{0,3}$`)

// searchBoards: GET /api/boards/search?q=&location=&sources=a,b&sort=relevance&page=1&maxAge=30
// plus the optional filters in parseFilters.
func (h *handler) searchBoards(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	keywords, ok1 := single(q, "q", "", 100)
	location, ok2 := single(q, "location", "", 100)
	rawSources, ok3 := single(q, "sources", "", 400)
	sortKey, ok4 := single(q, "sort", "relevance", 20)
	pageText, ok5 := single(q, "page", "1", 4)
	maxAge, ok6 := single(q, "maxAge", domain.DefaultMaxAge, 4)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
		writeError(w, http.StatusBadRequest, "q, location, sources, sort, page and maxAge must each be given once")
		return
	}
	if _, ok := domain.MaxAgeOptions[maxAge]; !ok {
		writeError(w, http.StatusBadRequest, "maxAge must be one of: 1, 3, 7, 14, 30, 90, any (days)")
		return
	}
	known := map[string]bool{}
	ids := make([]string, 0, len(h.search.Boards()))
	for _, b := range h.search.Boards() {
		known[b.ID] = true
		ids = append(ids, b.ID)
	}
	var sources []string
	for _, s := range strings.Split(rawSources, ",") {
		if s = strings.TrimSpace(s); s != "" {
			sources = append(sources, s)
		}
	}
	if len(sources) == 0 || !allKnown(sources, known) {
		writeError(w, http.StatusBadRequest, "sources must be a comma-separated subset of: "+strings.Join(ids, ", "))
		return
	}
	if !contains(usecase.SortKeys, sortKey) {
		writeError(w, http.StatusBadRequest, "sort must be one of: "+strings.Join(usecase.SortKeys, ", "))
		return
	}
	if !pagePattern.MatchString(pageText) {
		writeError(w, http.StatusBadRequest, "page must be a positive integer")
		return
	}
	page, _ := strconv.Atoi(pageText)
	params := usecase.SearchParams{Keywords: keywords, Location: location, Sources: sources, Sort: sortKey, Page: page, MaxAge: maxAge}
	if msg := parseFilters(q, &params); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	result, err := h.search.Search(r.Context(), params)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, presentSearch(result))
}

// clearCache: POST /api/cache/clear (same-origin JSON only; the Refresh button).
func (h *handler) clearCache(w http.ResponseWriter, r *http.Request) {
	if _, ok := readJSONBody(w, r, maxBodyBytes); !ok {
		return
	}
	cleared, err := h.search.ClearCache(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	h.log.Info("cache cleared", "entries", cleared)
	writeJSON(w, http.StatusOK, map[string]int{"cleared": cleared})
}

// fail logs the details and returns a generic message.
func (h *handler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, usecase.ErrNoValidSources) {
		writeError(w, http.StatusBadRequest, "No valid sources selected")
		return
	}
	h.log.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "Internal server error")
}

// single reads a query parameter given at most once, trimmed and capped at maxRunes.
func single(q map[string][]string, key, fallback string, maxRunes int) (string, bool) {
	values, present := q[key]
	if !present {
		return fallback, true
	}
	if len(values) != 1 {
		return "", false
	}
	v := []rune(strings.TrimSpace(values[0]))
	if len(v) > maxRunes {
		v = v[:maxRunes]
	}
	return string(v), true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Default().Warn("writing response failed", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func lowerSet(values []string) map[string]bool {
	m := make(map[string]bool, len(values))
	for _, v := range values {
		m[strings.ToLower(strings.TrimSpace(v))] = true
	}
	return m
}

func allKnown(ids []string, known map[string]bool) bool {
	for _, id := range ids {
		if !known[id] {
			return false
		}
	}
	return true
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
