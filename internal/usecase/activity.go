package usecase

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// BoardActivity is what the service has seen from one board since it started.
type BoardActivity struct {
	Board         domain.Board
	Fetches       int       // real network fetches (cache hits don't count)
	Failures      int       // fetches that failed
	LastFetchAt   time.Time // zero until the first fetch
	LastSuccessAt time.Time
	LastJobCount  int    // jobs returned by the last successful fetch
	LastError     string // short, generic description of the last failure; "" if the last fetch succeeded
}

// Failing reports whether the most recent fetch failed.
func (b BoardActivity) Failing() bool { return b.LastError != "" }

// SearchActivity counts searches served since the service started.
type SearchActivity struct {
	Total  int
	Cached int // answered from the search cache
	LastAt time.Time
}

// activity records board fetches and searches. It is safe for concurrent use.
type activity struct {
	mu       sync.Mutex
	order    []string
	boards   map[string]*BoardActivity
	searches SearchActivity
}

func newActivity(sources []JobSource) *activity {
	a := &activity{boards: make(map[string]*BoardActivity, len(sources))}
	for _, src := range sources {
		b := src.Board()
		a.order = append(a.order, b.ID)
		a.boards[b.ID] = &BoardActivity{Board: b}
	}
	return a
}

func (a *activity) recordFetch(boardID string, at time.Time, jobs int, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, ok := a.boards[boardID]
	if !ok {
		return
	}
	b.Fetches++
	b.LastFetchAt = at
	if err != nil {
		b.Failures++
		b.LastError = describeFetchError(err)
		return
	}
	b.LastSuccessAt, b.LastJobCount, b.LastError = at, jobs, ""
}

func (a *activity) recordSearch(at time.Time, cached bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.searches.Total++
	if cached {
		a.searches.Cached++
	}
	a.searches.LastAt = at
}

func (a *activity) snapshot() ([]BoardActivity, SearchActivity) {
	a.mu.Lock()
	defer a.mu.Unlock()
	boards := make([]BoardActivity, len(a.order))
	for i, id := range a.order {
		boards[i] = *a.boards[id]
	}
	return boards, a.searches
}

var httpStatus = regexp.MustCompile(`\bHTTP (\d{3})\b`)

// describeFetchError turns a fetch error into a short, generic description
// for the status page; details stay in the server log.
func describeFetchError(err error) string {
	msg := err.Error()
	switch {
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "Client.Timeout"):
		return "Timed out"
	case httpStatus.MatchString(msg):
		return "HTTP " + httpStatus.FindStringSubmatch(msg)[1]
	case strings.Contains(msg, "too large"):
		return "Response too large"
	case strings.Contains(msg, "decoding") || strings.Contains(msg, "parsing"):
		return "Unreadable response"
	}
	return "Network error"
}
