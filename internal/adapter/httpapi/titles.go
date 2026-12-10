package httpapi

import (
	"net/http"
	"regexp"
	"strconv"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

var limitPattern = regexp.MustCompile(`^[1-9][0-9]?$`)

// listTitles: GET /api/titles?q=&limit=, job-title suggestions for autocomplete.
func (h *handler) listTitles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query, ok1 := single(q, "q", "", domain.MaxTitleQueryRunes)
	limitText, ok2 := single(q, "limit", strconv.Itoa(domain.DefaultTitleSuggestions), 10)
	if !(ok1 && ok2) {
		writeError(w, http.StatusBadRequest, "q and limit must each be given once")
		return
	}
	if !limitPattern.MatchString(limitText) {
		writeError(w, http.StatusBadRequest, "limit must be an integer from 1 to 20")
		return
	}
	limit, _ := strconv.Atoi(limitText)
	if limit > domain.MaxTitleSuggestions {
		writeError(w, http.StatusBadRequest, "limit must be an integer from 1 to 20")
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"titles": domain.SuggestTitles(query, limit)})
}
