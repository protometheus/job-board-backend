package domain

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

// Target-role fit policy: compares a resume with a job title the user is
// aiming for, scores the fit 0–100, and lists the gaps with what to add or
// change. Pure: the title, the resume text and its profile go in.

// Requirement kinds, in priority order.
const (
	ReqTitle     = "title"     // a skill the job title names
	ReqCore      = "core"      // commonly required for the role
	ReqSeniority = "seniority" // experience level the title implies
	ReqWording   = "wording"   // the role's name appears in the resume
	ReqCommon    = "common"    // often listed, nice to have
)

// Suggestion priorities.
const (
	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"
)

// TargetRequirement is one thing the role asks for and whether the resume shows it.
type TargetRequirement struct {
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Met     bool     `json:"met"`
	Have    []string `json:"have"`    // resume skills that meet it
	Options []string `json:"options"` // skills that would meet it, when missing
}

// TargetSuggestion is one change to make, most important first.
type TargetSuggestion struct {
	Priority string `json:"priority"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

// TargetReport is the fit of a resume for one job title.
type TargetReport struct {
	Title        string              `json:"title"`
	Recognized   bool                `json:"recognized"` // false: no tech role or skill in the title
	Roles        []string            `json:"roles"`
	Seniority    string              `json:"seniority"` // implied by the title, or ""
	Score        int                 `json:"score"`
	Requirements []TargetRequirement `json:"requirements"`
	Suggestions  []TargetSuggestion  `json:"suggestions"`
}

// MaxTargetTitleRunes caps the job title input.
const MaxTargetTitleRunes = 100

var (
	genericTitle   = regexp.MustCompile(`(?i)\b(?:engineer|engineering|developer|programmer|swe|software|coder|architect)\b`)
	staffInTitle   = regexp.MustCompile(`(?i)\b(?:staff|principal|distinguished)\b`)
	seniorInTitle  = regexp.MustCompile(`(?i)\b(?:senior|sr\.?|lead)\b`)
	juniorInTitle  = regexp.MustCompile(`(?i)\b(?:junior|jr\.?|intern|entry[- ]level|graduate)\b`)
	levelWords     = regexp.MustCompile(`(?i)\b(?:staff|principal|distinguished|senior|sr\.?|lead|junior|jr\.?|intern|entry[- ]level|graduate|mid|mid-level|intermediate|i{1,3}|iv|[1-4])\b`)
	midInTitle     = regexp.MustCompile(`(?i)\b(?:mid|mid-level|intermediate)\b|\b(?:ii|2)$`)
	seniorityRank  = map[string]int{"Junior": 1, "Mid": 2, "Senior": 3, "Staff+": 4}
	seniorityYears = map[string]int{"Junior": 0, "Mid": 2, "Senior": 5, "Staff+": 8}
	kindWeight     = map[string]float64{ReqTitle: 3, ReqCore: 2, ReqSeniority: 2, ReqWording: 1, ReqCommon: 1}
)

const maxCommonReqs = 8

// AnalyzeTarget scores how well a resume fits a job title and what to change.
func AnalyzeTarget(title, resumeText string, p ResumeProfile) TargetReport {
	title = strings.Join(strings.Fields(title), " ")
	r := TargetReport{Title: title, Roles: rolesIn(newTextIndex(title), 1), Seniority: titleSeniority(title)}
	titleSkills := FindSkills(title)
	if len(r.Roles) == 0 {
		if !genericTitle.MatchString(title) && len(titleSkills) == 0 {
			r.Suggestions = []TargetSuggestion{{PriorityHigh, "Use a tech job title",
				"This title doesn't name a tech role or skill we know. Try one like “Backend Engineer”, “Senior React Developer” or “Data Engineer”."}}
			return r
		}
		r.Roles = []string{RoleGeneric}
	}
	r.Recognized = true
	r.Requirements = requirements(r, titleSkills, resumeText, p)
	r.Score = fitScore(r.Requirements)
	r.Suggestions = suggestions(r, p)
	return r
}

func titleSeniority(title string) string {
	switch {
	case staffInTitle.MatchString(title):
		return "Staff+"
	case seniorInTitle.MatchString(title):
		return "Senior"
	case juniorInTitle.MatchString(title):
		return "Junior"
	case midInTitle.MatchString(title):
		return "Mid"
	}
	return ""
}

func requirements(r TargetReport, titleSkills []SkillHit, text string, p ResumeProfile) []TargetRequirement {
	var out []TargetRequirement
	seen := map[string]bool{}
	add := func(req roleReq, kind string) {
		if seen[req.label] || (len(req.anyOf) == 1 && seen[req.anyOf[0]]) {
			return
		}
		seen[req.label] = true
		out = append(out, evaluate(req, kind, p))
	}
	for _, s := range titleSkills {
		add(one(s.Name), ReqTitle)
	}
	for _, role := range r.Roles {
		for _, req := range roleProfiles[role].core {
			add(req, ReqCore)
		}
	}
	if r.Seniority != "" {
		out = append(out, seniorityRequirement(r.Seniority, p))
	}
	out = append(out, TargetRequirement{Label: "Role named in resume", Kind: ReqWording, Met: wordingMet(r.Title, r.Roles, text),
		Have: []string{}, Options: []string{}})
	commons := 0
	for _, role := range r.Roles {
		for _, req := range roleProfiles[role].common {
			if commons < maxCommonReqs && !seen[req.label] {
				add(req, ReqCommon)
				commons++
			}
		}
	}
	return out
}

func evaluate(req roleReq, kind string, p ResumeProfile) TargetRequirement {
	tr := TargetRequirement{Label: req.label, Kind: kind, Have: []string{}, Options: []string{}}
	for _, s := range req.anyOf {
		if p.HasSkill(s) {
			tr.Have = append(tr.Have, s)
		}
	}
	tr.Met = len(tr.Have) > 0
	if !tr.Met {
		tr.Options = append(tr.Options, req.anyOf[:min(len(req.anyOf), 4)]...)
	}
	return tr
}

func seniorityRequirement(level string, p ResumeProfile) TargetRequirement {
	label := fmt.Sprintf("%s level (%d+ years)", level, seniorityYears[level])
	if level == "Junior" {
		label = "Junior level"
	}
	met := seniorityRank[p.Seniority] >= seniorityRank[level] || p.YearsExperience >= seniorityYears[level]
	if level == "Junior" {
		met = true
	}
	tr := TargetRequirement{Label: label, Kind: ReqSeniority, Met: met, Have: []string{}, Options: []string{}}
	if p.Seniority != "" {
		tr.Have = append(tr.Have, p.Seniority)
	}
	return tr
}

// wordingMet reports whether the resume names the role the way postings do:
// a family's phrase ("frontend"), or for a general title the title itself
// without level words ("Software Engineer"), since words like "engineer"
// appear in nearly every resume.
func wordingMet(title string, roles []string, text string) bool {
	t := newTextIndex(text)
	for _, role := range roles {
		if role == RoleGeneric {
			core := strings.Join(strings.Fields(levelWords.ReplaceAllString(title, " ")), " ")
			if core != "" && strings.Contains(strings.ToLower(text), strings.ToLower(core)) {
				return true
			}
			continue
		}
		for _, f := range roleFamilies {
			if f.name != role {
				continue
			}
			for _, a := range f.phrases {
				if t.count(a) > 0 {
					return true
				}
			}
		}
	}
	return false
}

func fitScore(reqs []TargetRequirement) int {
	var got, total float64
	for _, r := range reqs {
		w := kindWeight[r.Kind]
		total += w
		if r.Met {
			got += w
		}
	}
	if total == 0 {
		return 0
	}
	return int(math.Round(100 * got / total))
}
