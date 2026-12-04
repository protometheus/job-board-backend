package domain

import (
	"math"
	"time"
)

// MaxAgeOptions are the "Posted within" choices in days; "any" (nil) disables the filter.
var MaxAgeOptions = map[string]*int{
	"1": intPtr(1), "3": intPtr(3), "7": intPtr(7), "14": intPtr(14), "30": intPtr(30), "90": intPtr(90), "any": nil,
}

// DefaultMaxAge is one month.
const DefaultMaxAge = "30"

// nearMaxFraction flags jobs in the oldest third of the allowed window.
const nearMaxFraction = 2.0 / 3.0

func intPtr(n int) *int { return &n }

// Age returns a job's age in days (rounded to 0.1, never negative), and
// whether it is near the maxDays limit. ok is false when the job has no date.
func Age(j Job, now time.Time, maxDays *int) (ageDays float64, nearMax bool, ok bool) {
	if !j.HasPostedAt() {
		return 0, false, false
	}
	days := math.Max(0, now.Sub(j.PostedAt).Hours()/24)
	if maxDays != nil {
		limit := float64(*maxDays)
		nearMax = days >= limit*nearMaxFraction && days <= limit
	}
	return math.Round(days*10) / 10, nearMax, true
}

// WithinMaxAge reports whether a job passes the age filter. Undated jobs only pass "any".
func WithinMaxAge(j Job, now time.Time, maxDays *int) bool {
	if maxDays == nil {
		return true
	}
	ageDays, _, ok := Age(j, now, maxDays)
	return ok && ageDays <= float64(*maxDays)
}
