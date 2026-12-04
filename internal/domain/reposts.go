package domain

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// Repost detection: a "job" is its normalized title + company. Posting times
// more than RepostGap apart are separate posts; closer ones are the same post
// cross-listed on several boards. repostCount = separate posts − 1.

// RepostGap separates a repost from a cross-listing.
const RepostGap = 2 * 24 * time.Hour

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func normKey(s string) string {
	return strings.TrimSpace(nonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

// RepostKey identifies "the same job". It is "" when there is no company to
// tell jobs apart, so such jobs are never merged by title alone.
func RepostKey(j Job) string {
	company := normKey(j.Company)
	if company == "" {
		return ""
	}
	return normKey(j.Title) + "|" + company
}

// SummarizePosts counts separate posts among posting times and returns the latest one.
func SummarizePosts(times []time.Time) (repostCount int, last time.Time) {
	uniq := map[int64]time.Time{}
	for _, t := range times {
		if !t.IsZero() {
			uniq[t.UnixMilli()] = t
		}
	}
	if len(uniq) == 0 {
		return 0, time.Time{}
	}
	sorted := make([]time.Time, 0, len(uniq))
	for _, t := range uniq {
		sorted = append(sorted, t)
	}
	sort.Slice(sorted, func(i, k int) bool { return sorted[i].Before(sorted[k]) })
	clusters := 1
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Sub(sorted[i-1]) > RepostGap {
			clusters++
		}
	}
	return clusters - 1, sorted[len(sorted)-1]
}
