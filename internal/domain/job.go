// Package domain holds the job-search entities and the pure business policies
// (US eligibility, remote-friendliness, tech roles, relevance, reposts).
//
// It has no I/O and imports nothing from other internal packages, so every
// rule here is testable with plain values.
package domain

import "time"

// Job is one normalized job posting from a job board.
//
// Values are already sanitized by the board adapter: plain text only, https
// URLs only. SearchText is lowercased text used for keyword matching; it is
// never sent to clients.
type Job struct {
	ID            string    `json:"id"`
	Source        string    `json:"source"`
	SourceName    string    `json:"sourceName"`
	Title         string    `json:"title"`
	Company       string    `json:"company"`
	Location      string    `json:"location"`
	WorkplaceType string    `json:"workplaceType"`
	PostedAt      time.Time `json:"postedAt"`
	Salary        string    `json:"salary"`
	Tags          []string  `json:"tags"`
	URL           string    `json:"url"`
	ApplyURL      string    `json:"applyUrl"`
	Description   string    `json:"description"`
	SearchText    string    `json:"searchText"`
}

// HasPostedAt reports whether the board supplied a posting time.
func (j Job) HasPostedAt() bool { return !j.PostedAt.IsZero() }

// Board describes a job board shown to users.
type Board struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Homepage string `json:"homepage"`
}

// RankedJob is a search result: a job plus the facts computed for it.
type RankedJob struct {
	Job
	RepostCount    int        // separate earlier posts of the same job
	LastRepostedAt *time.Time // newest posting time when RepostCount > 0
	AgeDays        *float64   // nil when the board gave no posting time
	NearMaxAge     bool       // in the oldest third of the chosen age window
	Match          *Match     // fit with the uploaded resume; nil when there's none or too little to judge
}
