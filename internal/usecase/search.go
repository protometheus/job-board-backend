package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

const (
	searchTTL          = 15 * time.Minute
	searchCacheVersion = 1    // bump when cached filtering or ranking changes
	maxStored          = 1000 // jobs kept per cached search, before the age filter and cap
)

// SortKeys are the accepted sort orders; "relevance" keeps the ranked order.
var SortKeys = []string{"relevance", "newest", "title", "company"}

// ErrNoValidSources means none of the requested boards exist.
var ErrNoValidSources = errors.New("no valid sources selected")

// SearchParams is one search request.
type SearchParams struct {
	Keywords string
	Location string
	Sources  []string
	Sort     string // one of SortKeys; "" means relevance
	Page     int    // 1-based; clamped to the available pages
	MaxAge   string // a key of domain.MaxAgeOptions; "" means the default
}

// SourceStatus reports how one board did in a search.
type SourceStatus struct {
	Board     domain.Board `json:"board"`
	Count     int          `json:"count"`
	Cached    bool         `json:"cached"`
	FetchedAt time.Time    `json:"fetchedAt"`
	Error     string       `json:"error,omitempty"`
}

// SearchPage is one page of results.
type SearchPage struct {
	Jobs         []domain.RankedJob
	Total        int
	Page         int
	Pages        int
	PageSize     int
	Sort         string
	MaxAge       string
	NearMaxCount int // across all pages
	Sources      []SourceStatus
	Cached       bool
	SearchedAt   time.Time
}

// searchResult is the memoized, unpaged result of a search.
type searchResult struct {
	Jobs    []collapsedJob `json:"jobs"`
	Sources []SourceStatus `json:"sources"`
}

// BoardSearch searches the selected job boards and merges their results.
type BoardSearch struct {
	sources    []JobSource
	byID       map[string]JobSource
	cache      Cache
	memo       *memoizer
	history    PostingHistory
	now        Clock
	maxResults int
	pageSize   int
	log        *slog.Logger
	activity   *activity // board fetches and searches, for the status report
}

// BoardSearchDeps are BoardSearch's dependencies. History may be nil.
type BoardSearchDeps struct {
	Sources    []JobSource
	Cache      Cache
	History    PostingHistory
	Now        Clock
	MaxResults int
	PageSize   int
	Log        *slog.Logger
}

// NewBoardSearch builds the search use case.
func NewBoardSearch(d BoardSearchDeps) *BoardSearch {
	byID := make(map[string]JobSource, len(d.Sources))
	for _, src := range d.Sources {
		byID[src.Board().ID] = src
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &BoardSearch{sources: d.Sources, byID: byID, cache: d.Cache, memo: newMemoizer(d.Cache), history: d.History,
		now: d.Now, maxResults: d.MaxResults, pageSize: d.PageSize, log: d.Log, activity: newActivity(d.Sources)}
}

// Boards lists the selectable boards in display order.
func (s *BoardSearch) Boards() []domain.Board {
	out := make([]domain.Board, len(s.sources))
	for i, src := range s.sources {
		out[i] = src.Board()
	}
	return out
}

// ClearCache empties the result cache so the next search fetches fresh data.
// The posting history is kept.
func (s *BoardSearch) ClearCache(ctx context.Context) (int, error) {
	s.memo.forget()
	return s.cache.Clear(ctx)
}

func normalizeQuery(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// Search returns one page. Order: age filter → cap (by relevance) → sort → page,
// all applied after the cache, so paging, sorting and the age filter never refetch.
func (s *BoardSearch) Search(ctx context.Context, p SearchParams) (SearchPage, error) {
	result, cached, searchedAt, err := s.fullSearch(ctx, p)
	if err != nil {
		return SearchPage{}, err
	}
	s.activity.recordSearch(s.now(), cached)
	maxAgeKey := p.MaxAge
	if _, ok := domain.MaxAgeOptions[maxAgeKey]; !ok {
		maxAgeKey = domain.DefaultMaxAge
	}
	maxDays := domain.MaxAgeOptions[maxAgeKey]
	now := s.now()

	capped := make([]domain.RankedJob, 0, min(len(result.Jobs), s.maxResults))
	nearMaxCount := 0
	shownBySource := map[string]int{}
	for _, c := range result.Jobs {
		if len(capped) == s.maxResults {
			break
		}
		if !domain.WithinMaxAge(c.Job, now, maxDays) {
			continue
		}
		rj := domain.RankedJob{Job: c.Job, RepostCount: c.RepostCount, LastRepostedAt: c.LastRepostedAt}
		if age, near, ok := domain.Age(c.Job, now, maxDays); ok {
			rj.AgeDays, rj.NearMaxAge = &age, near
		}
		if rj.NearMaxAge {
			nearMaxCount++
		}
		shownBySource[c.Source]++
		capped = append(capped, rj)
	}

	sortKey := p.Sort
	if !contains(SortKeys, sortKey) {
		sortKey = "relevance"
	}
	sortJobs(capped, sortKey)

	pages := max(1, (len(capped)+s.pageSize-1)/s.pageSize)
	page := min(max(1, p.Page), pages)
	start := min((page-1)*s.pageSize, len(capped))
	end := min(start+s.pageSize, len(capped))

	// Per-board counts reflect what's shown after the age filter and cap.
	sources := make([]SourceStatus, len(result.Sources))
	for i, st := range result.Sources {
		if st.Error == "" {
			st.Count = shownBySource[st.Board.ID]
		}
		sources[i] = st
	}

	return SearchPage{Jobs: capped[start:end], Total: len(capped), Page: page, Pages: pages, PageSize: s.pageSize,
		Sort: sortKey, MaxAge: maxAgeKey, NearMaxCount: nearMaxCount, Sources: sources, Cached: cached,
		SearchedAt: searchedAt}, nil
}

// fullSearch returns the memoized, unpaged result for a query.
func (s *BoardSearch) fullSearch(ctx context.Context, p SearchParams) (searchResult, bool, time.Time, error) {
	ids := uniqueKnown(p.Sources, s.byID)
	if len(ids) == 0 {
		return searchResult{}, false, time.Time{}, ErrNoValidSources
	}
	key := fmt.Sprintf("search:v%d:%s:%s:%s", searchCacheVersion, strings.Join(ids, ","),
		normalizeQuery(p.Keywords), normalizeQuery(p.Location))

	var result searchResult
	if createdAt, ok, err := s.cache.Get(ctx, key, &result); err != nil {
		return searchResult{}, false, time.Time{}, err
	} else if ok {
		return result, true, createdAt, nil
	}

	result = s.runSearch(ctx, p.Keywords, p.Location, ids)
	// Don't memoize a search where every board failed; try again next time.
	for _, st := range result.Sources {
		if st.Error == "" {
			if err := s.cache.Set(ctx, key, result, searchTTL); err != nil {
				s.log.Warn("caching search failed", "err", err)
			}
			break
		}
	}
	return result, false, s.now(), nil
}
