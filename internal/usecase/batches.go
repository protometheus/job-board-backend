package usecase

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// searchResult is a search's cached state: the jobs loaded so far, one segment
// per round of batches, and each board's cursor for its next batch. A board
// with no entry in Cursors has nothing more to give.
type searchResult struct {
	Segments   [][]collapsedJob  `json:"segments"`
	Cursors    map[string]string `json:"cursors"`
	Sources    []SourceStatus    `json:"sources"`
	SearchedAt time.Time         `json:"searchedAt"`
}

func newSearchResult(ids []string, byID map[string]JobSource, now time.Time) searchResult {
	r := searchResult{Cursors: make(map[string]string, len(ids)), Sources: make([]SourceStatus, len(ids)), SearchedAt: now}
	for i, id := range ids {
		r.Cursors[id] = "" // "" = the first batch
		r.Sources[i] = SourceStatus{Board: byID[id].Board()}
	}
	return r
}

// loadMore reads the next batch of every board that has one, in parallel, and
// appends the new jobs as one segment (ranked, interleaved, collapsed, and
// without jobs already loaded). A board that fails stops for this search.
func (s *BoardSearch) loadMore(ctx context.Context, r *searchResult, keywords, location string) {
	ids := make([]string, 0, len(r.Cursors))
	for id := range r.Cursors {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	type fetched struct {
		batch     Batch
		cached    bool
		createdAt time.Time
		err       error
	}
	results := make([]fetched, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f := &results[i]
			f.createdAt, f.cached, f.err = s.fetchSource(ctx, s.byID[id], keywords, r.Cursors[id], &f.batch)
		}()
	}
	wg.Wait()

	query := domain.BuildQuery(keywords)
	lists := make([][]domain.Job, len(ids))
	for i, id := range ids {
		f, st := results[i], r.status(id)
		if f.err != nil {
			s.log.Error("job board failed", "board", id, "err", f.err)
			st.Error = "Unavailable right now"
			delete(r.Cursors, id)
			continue
		}
		lists[i] = s.rank(ctx, f.batch.Jobs, query, location)
		st.Error, st.Cached, st.FetchedAt = "", f.cached, f.createdAt
		if f.batch.Next == "" {
			delete(r.Cursors, id)
		} else {
			r.Cursors[id] = f.batch.Next
		}
	}

	seen := map[string]bool{}
	for _, seg := range r.Segments {
		for _, c := range seg {
			seen[jobKey(c.Job)], seen["url:"+c.URL] = true, true
		}
	}
	segment := []collapsedJob{}
	for _, c := range s.collapseReposts(ctx, interleave(lists)) {
		if !seen[jobKey(c.Job)] && !seen["url:"+c.URL] {
			segment = append(segment, c)
		}
	}
	r.Segments = append(r.Segments, segment)
}

func (r *searchResult) status(id string) *SourceStatus {
	for i := range r.Sources {
		if r.Sources[i].Board.ID == id {
			return &r.Sources[i]
		}
	}
	r.Sources = append(r.Sources, SourceStatus{Board: domain.Board{ID: id}})
	return &r.Sources[len(r.Sources)-1]
}

// visibleJobs is the loaded result after the age filter, sorted segment by segment.
type visibleJobs struct {
	jobs    []domain.RankedJob
	nearMax int
	sources []SourceStatus // counts reflect the jobs shown
}

// shape is how loaded jobs are narrowed and ordered after the cache.
type shape struct {
	maxDays *int
	sortKey string
	profile *domain.ResumeProfile // nil without a resume
	filter  domain.JobFilter
}

func (s *BoardSearch) visible(r searchResult, sh shape) visibleJobs {
	now := s.now()
	v := visibleJobs{jobs: []domain.RankedJob{}}
	shown := map[string]int{}
	for _, seg := range r.Segments {
		start := len(v.jobs)
		for _, c := range seg {
			if !domain.WithinMaxAge(c.Job, now, sh.maxDays) || !sh.filter.Allows(c.Job) {
				continue
			}
			rj := domain.RankedJob{Job: c.Job, RepostCount: c.RepostCount, LastRepostedAt: c.LastRepostedAt}
			if age, near, ok := domain.Age(c.Job, now, sh.maxDays); ok {
				rj.AgeDays, rj.NearMaxAge = &age, near
			}
			if rj.NearMaxAge {
				v.nearMax++
			}
			shown[c.Source]++
			v.jobs = append(v.jobs, rj)
		}
		if sh.sortKey == "match" {
			scoreMatches(v.jobs[start:], sh.profile) // the sort needs every score, not just the page's
		}
		sortJobs(v.jobs[start:], sh.sortKey)
	}
	v.sources = make([]SourceStatus, len(r.Sources))
	for i, st := range r.Sources {
		if st.Error == "" {
			st.Count = shown[st.Board.ID]
		}
		v.sources[i] = st
	}
	return v
}

// keyedLocks serializes requests for the same search, so two "Load more"
// clicks never fetch or append the same batch twice. Entries are removed
// when no request holds them.
type keyedLocks struct {
	mu sync.Mutex
	m  map[string]*keyedLock
}

type keyedLock struct {
	sync.Mutex
	refs int
}

func newKeyedLocks() *keyedLocks { return &keyedLocks{m: map[string]*keyedLock{}} }

// lock acquires key's lock and returns its release function.
func (k *keyedLocks) lock(key string) func() {
	k.mu.Lock()
	l := k.m[key]
	if l == nil {
		l = &keyedLock{}
		k.m[key] = l
	}
	l.refs++
	k.mu.Unlock()

	l.Lock()
	return func() {
		l.Unlock()
		k.mu.Lock()
		if l.refs--; l.refs == 0 {
			delete(k.m, key)
		}
		k.mu.Unlock()
	}
}
