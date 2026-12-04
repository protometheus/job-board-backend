package httpapi

import (
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// Response DTOs. The JSON shapes match what the frontend expects; domain
// types never reach the wire directly (e.g. SearchText is never exposed).

type jobDTO struct {
	ID             string   `json:"id"`
	Source         string   `json:"source"`
	SourceName     string   `json:"sourceName"`
	Title          string   `json:"title"`
	Company        string   `json:"company"`
	Location       string   `json:"location"`
	WorkplaceType  string   `json:"workplaceType"`
	PostedAt       string   `json:"postedAt"` // ISO 8601, or "" when unknown
	Salary         string   `json:"salary"`
	Tags           []string `json:"tags"`
	URL            string   `json:"url"`
	ApplyURL       string   `json:"applyUrl"`
	Description    string   `json:"description"`
	AgeDays        *float64 `json:"ageDays"`
	NearMaxAge     bool     `json:"nearMaxAge"`
	RepostCount    int      `json:"repostCount"`
	LastRepostedAt *string  `json:"lastRepostedAt"`
}

type sourceDTO struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Homepage  string  `json:"homepage"`
	Count     int     `json:"count"`
	Cached    *bool   `json:"cached,omitempty"`
	FetchedAt *string `json:"fetchedAt,omitempty"`
	Error     string  `json:"error,omitempty"`
}

type searchDTO struct {
	Count        int         `json:"count"`
	Jobs         []jobDTO    `json:"jobs"`
	Total        int         `json:"total"`
	Page         int         `json:"page"`
	PageSize     int         `json:"pageSize"`
	HasMore      bool        `json:"hasMore"`
	Sort         string      `json:"sort"`
	MaxAge       string      `json:"maxAge"`
	NearMaxCount int         `json:"nearMaxCount"`
	Sources      []sourceDTO `json:"sources"`
	Cached       bool        `json:"cached"`
	SearchedAt   string      `json:"searchedAt"`
}

// isoTime formats like JavaScript's toISOString (UTC, milliseconds, "Z").
func isoTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func presentJob(j domain.RankedJob) jobDTO {
	tags := j.Tags
	if tags == nil {
		tags = []string{}
	}
	dto := jobDTO{ID: j.ID, Source: j.Source, SourceName: j.SourceName, Title: j.Title, Company: j.Company,
		Location: j.Location, WorkplaceType: j.WorkplaceType, PostedAt: isoTime(j.PostedAt), Salary: j.Salary,
		Tags: tags, URL: j.URL, ApplyURL: j.ApplyURL, Description: j.Description, AgeDays: j.AgeDays, NearMaxAge: j.NearMaxAge,
		RepostCount: j.RepostCount}
	if j.LastRepostedAt != nil {
		s := isoTime(*j.LastRepostedAt)
		dto.LastRepostedAt = &s
	}
	return dto
}

func presentSource(s usecase.SourceStatus) sourceDTO {
	dto := sourceDTO{ID: s.Board.ID, Name: s.Board.Name, Homepage: s.Board.Homepage, Count: s.Count, Error: s.Error}
	if s.Error == "" {
		cached, fetched := s.Cached, isoTime(s.FetchedAt)
		dto.Cached, dto.FetchedAt = &cached, &fetched
	}
	return dto
}

func presentSearch(p usecase.SearchPage) searchDTO {
	jobs := make([]jobDTO, len(p.Jobs))
	for i, j := range p.Jobs {
		jobs[i] = presentJob(j)
	}
	sources := make([]sourceDTO, len(p.Sources))
	for i, s := range p.Sources {
		sources[i] = presentSource(s)
	}
	return searchDTO{Count: len(jobs), Jobs: jobs, Total: p.Total, Page: p.Page, PageSize: p.PageSize, HasMore: p.HasMore,
		Sort: p.Sort, MaxAge: p.MaxAge, NearMaxCount: p.NearMaxCount, Sources: sources, Cached: p.Cached,
		SearchedAt: isoTime(p.SearchedAt)}
}
