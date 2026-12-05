package domain

import "strings"

// Result filters the user can turn on, applied after the cache like the age
// window: a fully remote workplace, a listed salary, the title's level, and
// companies to leave out.

// LevelOptions maps the level filter's query values to title seniority.
var LevelOptions = map[string]string{"junior": "Junior", "mid": "Mid", "senior": "Senior", "staff": "Staff+"}

// JobFilter narrows a result list. The zero value allows every job.
type JobFilter struct {
	FullyRemote      bool     // leave out Hybrid jobs
	SalaryListed     bool     // only jobs that state a salary
	Levels           []string // values of LevelOptions; empty means any level
	ExcludeCompanies []string // compared case-insensitively, whole name
}

// JobLevel is the level a job title implies; a title with no level word
// ("Software Engineer") counts as Mid.
func JobLevel(j Job) string {
	if l := titleSeniority(j.Title); l != "" {
		return l
	}
	return "Mid"
}

// Allows reports whether the job passes every filter that is on.
func (f JobFilter) Allows(j Job) bool {
	if f.FullyRemote && strings.EqualFold(strings.TrimSpace(j.WorkplaceType), "Hybrid") {
		return false
	}
	if f.SalaryListed && strings.TrimSpace(j.Salary) == "" {
		return false
	}
	if len(f.Levels) > 0 && !containsFold(f.Levels, JobLevel(j)) {
		return false
	}
	return !containsFold(f.ExcludeCompanies, strings.TrimSpace(j.Company))
}

func containsFold(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(strings.TrimSpace(x), v) {
			return true
		}
	}
	return false
}
