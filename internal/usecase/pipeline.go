package usecase

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// Fetching and ranking one board batch, and sorting.

// fetchSource fetches one batch of a board, memoized per its TTL. Feed-style
// boards ignore keywords, so one cached batch serves every query.
func (s *BoardSearch) fetchSource(ctx context.Context, src JobSource, keywords, cursor string, dst *Batch) (time.Time, bool, error) {
	scope := "*feed*"
	if src.SearchesServerSide() {
		scope = normalizeQuery(keywords)
	}
	key := fmt.Sprintf("provider:v%d:%s:%s:%s", src.CacheVersion(), src.Board().ID, scope, cursor)
	return s.memo.do(ctx, key, src.TTL(), dst, s.now, func(ctx context.Context) error {
		batch, err := src.FetchBatch(ctx, keywords, cursor)
		s.activity.recordFetch(src.Board().ID, s.now(), len(batch.Jobs), err)
		*dst = batch
		return err
	})
}

// rank applies the US / remote / tech / description policies, records eligible postings,
// then keeps keyword and location matches, best first (stable).
func (s *BoardSearch) rank(ctx context.Context, jobs []domain.Job, q domain.Query, location string) []domain.Job {
	eligible := make([]domain.Job, 0, len(jobs))
	for _, j := range jobs {
		if domain.IsUSLocation(j.Location) && domain.IsRemoteFriendly(j) && domain.IsTechJob(j) && domain.HasDescription(j) {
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
	case "match":
		sort.SliceStable(jobs, func(i, k int) bool { return matchScore(jobs[i]) > matchScore(jobs[k]) })
	}
}

// matchScore orders unscored jobs after every scored one.
func matchScore(j domain.RankedJob) int {
	if j.Match == nil {
		return -1
	}
	return j.Match.Score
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
