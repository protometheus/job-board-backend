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
	searchCacheVersion = 3 // bump when cached filtering, ranking or the stored shape changes
	// maxRoundsPerRequest bounds how many batches one request may fetch from
	// each board while filling a page, so a request never fetches everything.
	maxRoundsPerRequest = 3
)

// SortKeys are the accepted sort orders; "relevance" keeps the ranked order,
// "match" puts the best resume matches first (relevance order without a resume).
var SortKeys = []string{"relevance", "newest", "title", "company", "match"}

// ErrNoValidSources means none of the requested boards exist.
var ErrNoValidSources = errors.New("no valid sources selected")

// SearchParams is one search request.
type SearchParams struct {
	Keywords string
	Location string
	Sources  []string
	Sort     string // one of SortKeys; "" means relevance
	Page     int    // 1-based; more batches are fetched as needed to fill it
	MaxAge   string // a key of domain.MaxAgeOptions; "" means the default
	// Filters, applied after the cache like MaxAge.
	FullyRemote      bool
	SalaryListed     bool
	Levels           []string // keys of domain.LevelOptions
	ExcludeCompanies []string
}

// filter turns the request's filter fields into the domain's JobFilter; unknown levels are ignored.
func (p SearchParams) filter() domain.JobFilter {
	f := domain.JobFilter{FullyRemote: p.FullyRemote, SalaryListed: p.SalaryListed, ExcludeCompanies: p.ExcludeCompanies}
	for _, l := range p.Levels {
		if level, ok := domain.LevelOptions[l]; ok {
			f.Levels = append(f.Levels, level)
		}
	}
	return f
}

// SourceStatus reports how one board did in a search.
type SourceStatus struct {
	Board     domain.Board `json:"board"`
	Count     int          `json:"count"`
	Cached    bool         `json:"cached"`
	FetchedAt time.Time    `json:"fetchedAt"`
	Error     string       `json:"error,omitempty"`
}

// SearchPage is one page of results. Total counts the jobs loaded so far;
// HasMore is true while loaded jobs remain past this page or a board has
// more batches.
type SearchPage struct {
	Jobs         []domain.RankedJob
	Total        int
	Page         int
	PageSize     int
	HasMore      bool
	Sort         string
	MaxAge       string
	NearMaxCount int // across all loaded jobs
	Sources      []SourceStatus
	Cached       bool
	SearchedAt   time.Time
}

// BoardSearch searches the selected job boards and merges their results.
type BoardSearch struct {
	sources  []JobSource
	byID     map[string]JobSource
	cache    Cache
	memo     *memoizer
	history  PostingHistory
	now      Clock
	pageSize int
	log      *slog.Logger
	activity *activity // board fetches and searches, for the status report
	locks    *keyedLocks
	resumes  ResumeReader // nil disables match scores
}

// BoardSearchDeps are BoardSearch's dependencies. History and Resumes may be nil.
type BoardSearchDeps struct {
	Sources  []JobSource
	Cache    Cache
	History  PostingHistory
	Resumes  ResumeReader
	Now      Clock
	PageSize int
	Log      *slog.Logger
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
		now: d.Now, pageSize: d.PageSize, log: d.Log, activity: newActivity(d.Sources), locks: newKeyedLocks(), resumes: d.Resumes}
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

// Search returns one page. Results are built incrementally: the first request
// reads one batch from each board; a later page that runs past the loaded jobs
// reads the next batch only from boards that have more. Loaded jobs never move
// between pages, because each batch is sorted only within itself.
func (s *BoardSearch) Search(ctx context.Context, p SearchParams) (SearchPage, error) {
	ids := uniqueKnown(p.Sources, s.byID)
	if len(ids) == 0 {
		return SearchPage{}, ErrNoValidSources
	}
	key := fmt.Sprintf("search:v%d:%s:%s:%s", searchCacheVersion, strings.Join(ids, ","),
		normalizeQuery(p.Keywords), normalizeQuery(p.Location))
	defer s.locks.lock(key)()

	result, cached, err := s.loadResult(ctx, key, ids)
	if err != nil {
		return SearchPage{}, err
	}
	maxAgeKey := p.MaxAge
	if _, ok := domain.MaxAgeOptions[maxAgeKey]; !ok {
		maxAgeKey = domain.DefaultMaxAge
	}
	maxDays := domain.MaxAgeOptions[maxAgeKey]
	sortKey := p.Sort
	if !contains(SortKeys, sortKey) {
		sortKey = "relevance"
	}
	want := max(1, p.Page) * s.pageSize
	sh := shape{maxDays: maxDays, sortKey: sortKey, profile: s.resumeProfile(ctx), filter: p.filter()}

	v := s.visible(result, sh)
	grew := false
	for round := 0; len(v.jobs) < want && len(result.Cursors) > 0 && round < maxRoundsPerRequest; round++ {
		s.loadMore(ctx, &result, p.Keywords, p.Location)
		v, grew = s.visible(result, sh), true
	}
	if grew {
		s.saveResult(ctx, key, result)
	}
	fromCache := cached && !grew
	s.activity.recordSearch(s.now(), fromCache)

	pages := max(1, (len(v.jobs)+s.pageSize-1)/s.pageSize)
	page := min(max(1, p.Page), pages)
	start := min((page-1)*s.pageSize, len(v.jobs))
	end := min(start+s.pageSize, len(v.jobs))
	if sortKey != "match" {
		scoreMatches(v.jobs[start:end], sh.profile)
	}
	return SearchPage{Jobs: v.jobs[start:end], Total: len(v.jobs), Page: page, PageSize: s.pageSize,
		HasMore: end < len(v.jobs) || len(result.Cursors) > 0, Sort: sortKey, MaxAge: maxAgeKey,
		NearMaxCount: v.nearMax, Sources: v.sources, Cached: fromCache, SearchedAt: result.SearchedAt}, nil
}

// loadResult returns the cached search state, or a fresh one whose boards all
// start at their first batch.
func (s *BoardSearch) loadResult(ctx context.Context, key string, ids []string) (searchResult, bool, error) {
	var result searchResult
	if _, ok, err := s.cache.Get(ctx, key, &result); err != nil {
		return searchResult{}, false, err
	} else if ok {
		return result, true, nil
	}
	return newSearchResult(ids, s.byID, s.now()), false, nil
}

// saveResult caches the search state, unless every board failed (try again next time).
func (s *BoardSearch) saveResult(ctx context.Context, key string, result searchResult) {
	for _, st := range result.Sources {
		if st.Error == "" {
			if err := s.cache.Set(ctx, key, result, searchTTL); err != nil {
				s.log.Warn("caching search failed", "err", err)
			}
			return
		}
	}
}
