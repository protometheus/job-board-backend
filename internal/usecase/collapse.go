package usecase

import (
	"context"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// collapsedJob is a job after duplicate collapsing, as stored in the search cache.
type collapsedJob struct {
	domain.Job
	RepostCount    int        `json:"repostCount"`
	LastRepostedAt *time.Time `json:"lastRepostedAt"`
}

// interleave alternates between boards so no single board dominates the top results.
func interleave(lists [][]domain.Job) []domain.Job {
	longest := 0
	for _, l := range lists {
		longest = max(longest, len(l))
	}
	out := make([]domain.Job, 0)
	for i := 0; i < longest; i++ {
		for _, l := range lists {
			if i < len(l) {
				out = append(out, l[i])
			}
		}
	}
	return out
}

// jobKey identifies a job for duplicate collapsing: its repost key, else its URL.
func jobKey(j domain.Job) string {
	if k := domain.RepostKey(j); k != "" {
		return k
	}
	return "url:" + j.URL
}

// recordPostings remembers every eligible posting so later searches can spot reposts.
func (s *BoardSearch) recordPostings(ctx context.Context, jobs []domain.Job) {
	if s.history == nil {
		return
	}
	postings := make([]Posting, 0, len(jobs))
	for _, j := range jobs {
		if key := domain.RepostKey(j); key != "" && j.HasPostedAt() {
			postings = append(postings, Posting{Key: key, URL: j.URL, PostedAt: j.PostedAt})
		}
	}
	if len(postings) == 0 {
		return
	}
	if err := s.history.Record(ctx, postings); err != nil {
		s.log.Warn("recording posting history failed", "err", err)
	}
}

// collapseReposts keeps one result per job (same URL, or same title + company),
// in relevance order. The newest posting represents the job and gains its
// repost count, using both the current results and the posting history.
func (s *BoardSearch) collapseReposts(ctx context.Context, jobs []domain.Job) []collapsedJob {
	keyOf := jobKey
	groups := map[string][]domain.Job{}
	for _, j := range jobs {
		k := keyOf(j)
		groups[k] = append(groups[k], j)
	}

	out := make([]collapsedJob, 0, len(groups))
	emitted := map[string]bool{}
	seenURLs := map[string]bool{}
	for _, j := range jobs {
		k := keyOf(j)
		if emitted[k] {
			continue
		}
		emitted[k] = true

		members := groups[k]
		newest := members[0]
		for _, m := range members[1:] {
			if m.PostedAt.After(newest.PostedAt) {
				newest = m
			}
		}
		if seenURLs[newest.URL] {
			continue
		}
		times := make([]time.Time, 0, len(members))
		for _, m := range members {
			seenURLs[m.URL] = true
			times = append(times, m.PostedAt)
		}
		if key := domain.RepostKey(newest); key != "" && s.history != nil {
			past, err := s.history.PostedTimes(ctx, key)
			if err != nil {
				s.log.Warn("reading posting history failed", "err", err)
			}
			times = append(times, past...)
		}

		c := collapsedJob{Job: newest}
		if count, last := domain.SummarizePosts(times); count > 0 {
			c.RepostCount, c.LastRepostedAt = count, &last
		}
		out = append(out, c)
	}
	return out
}
