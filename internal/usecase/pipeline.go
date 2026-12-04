package usecase

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// The fetch → rank → collapse pipeline behind a (cache-missing) search.

func (s *BoardSearch) runSearch(ctx context.Context, keywords, location string, ids []string) searchResult {
	type fetched struct {
		jobs      []domain.Job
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
			f.createdAt, f.cached, f.err = s.fetchSource(ctx, s.byID[id], keywords, &f.jobs)
		}()
	}
	wg.Wait()

	query := domain.BuildQuery(keywords)
	lists := make([][]domain.Job, len(ids))
	statuses := make([]SourceStatus, len(ids))
	for i, id := range ids {
		src, f := s.byID[id], results[i]
		statuses[i] = SourceStatus{Board: src.Board()}
		if f.err != nil {
			s.log.Error("job board failed", "board", id, "err", f.err)
			statuses[i].Error = "Unavailable right now"
			continue
		}
		lists[i] = s.rank(ctx, f.jobs, query, location)
		statuses[i].Count, statuses[i].Cached, statuses[i].FetchedAt = len(lists[i]), f.cached, f.createdAt
	}

	jobs := s.collapseReposts(ctx, interleave(lists))
	if len(jobs) > maxStored {
		jobs = jobs[:maxStored]
	}
	return searchResult{Jobs: jobs, Sources: statuses}
}

// fetchSource fetches one board, memoized per its TTL. Feed-style boards
// ignore keywords, so one cached feed serves every query.
func (s *BoardSearch) fetchSource(ctx context.Context, src JobSource, keywords string, dst *[]domain.Job) (time.Time, bool, error) {
	scope := "*feed*"
	if src.SearchesServerSide() {
		scope = normalizeQuery(keywords)
	}
	key := fmt.Sprintf("provider:v%d:%s:%s", src.CacheVersion(), src.Board().ID, scope)
	return s.memo.do(ctx, key, src.TTL(), dst, s.now, func(ctx context.Context) error {
		jobs, err := src.FetchJobs(ctx, keywords)
		s.activity.recordFetch(src.Board().ID, s.now(), len(jobs), err)
		*dst = jobs
		return err
	})
}

// rank applies the US / remote / tech policies, records eligible postings,
// then keeps keyword and location matches, best first (stable).
func (s *BoardSearch) rank(ctx context.Context, jobs []domain.Job, q domain.Query, location string) []domain.Job {
	eligible := make([]domain.Job, 0, len(jobs))
	for _, j := range jobs {
		if domain.IsUSLocation(j.Location) && domain.IsRemoteFriendly(j) && domain.IsTechJob(j) {
			eligible = append(eligible, j)
		}
	}
	s.recordPostings(ctx, eligible)

	type scored struct {
		job   domain.Job
		score int
	}
	var matches []scored
	for _, j := range eligible {
		if !domain.MatchesLocation(j, location) {
			continue
		}
		if score := domain.Relevance(j, q); score > 0 {
			matches = append(matches, scored{j, score})
		}
	}
	sort.SliceStable(matches, func(i, k int) bool { return matches[i].score > matches[k].score })
	out := make([]domain.Job, len(matches))
	for i, m := range matches {
		out[i] = m.job
	}
	return out
}

func sortJobs(jobs []domain.RankedJob, key string) {
	switch key {
	case "newest":
		sort.SliceStable(jobs, func(i, k int) bool { return jobs[i].PostedAt.After(jobs[k].PostedAt) })
	case "title":
		sort.SliceStable(jobs, func(i, k int) bool { return strings.ToLower(jobs[i].Title) < strings.ToLower(jobs[k].Title) })
	case "company":
		sort.SliceStable(jobs, func(i, k int) bool { return strings.ToLower(jobs[i].Company) < strings.ToLower(jobs[k].Company) })
	}
}

func uniqueKnown(ids []string, known map[string]JobSource) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range ids {
		if _, ok := known[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
