package domain

import (
	"regexp"
	"strconv"
)

// Resume interpretation policy: what a resume says about its owner, read with
// the same skill catalog as job postings.

// InterpreterVersion identifies the rules below. Bump it when the catalog or
// the interpretation changes, so stored profiles can be flagged as stale.
const InterpreterVersion = 5 // 5: skill strengths

// ResumeProfile is the interpretation of a resume. It holds no resume text.
type ResumeProfile struct {
	Skills          []SkillHit    `json:"skills"`           // most-mentioned first
	Roles           []string      `json:"roles"`            // role families, e.g. "Backend"
	YearsExperience int           `json:"yearsExperience"`  // largest "N years" claim; 0 when none
	Seniority       string        `json:"seniority"`        // "Junior", "Mid", "Senior", "Staff+" or ""
	Wording         RoleWording   `json:"wording"`          // how it names roles, for the target fit
	ATS             ATSReport     `json:"ats"`              // set by the use case from AnalyzeATS
	Target          *TargetReport `json:"target,omitempty"` // fit for the job title given at upload, if any
}

// HasSkill reports whether the profile lists the named skill.
func (p ResumeProfile) HasSkill(name string) bool {
	for _, s := range p.Skills {
		if s.Name == name {
			return true
		}
	}
	return false
}

// Role families. A job's family comes from its title; a resume's from
// repeated mentions anywhere in it.
const (
	RoleBackend  = "Backend"
	RoleFrontend = "Frontend"
	RoleFull     = "Full-stack"
	RoleMobile   = "Mobile"
	RoleData     = "Data"
	RoleML       = "ML / AI"
	RoleDevOps   = "DevOps / SRE"
	RoleSecurity = "Security"
	RoleQA       = "QA"
	RoleDesign   = "Design"
)

var roleFamilies = []struct {
	name    string
	phrases []alias
}{
	{RoleBackend, aliases("backend", "back-end", "back end", "server-side")},
	{RoleFrontend, aliases("frontend", "front-end", "front end")},
	{RoleFull, aliases("full stack", "full-stack", "fullstack")},
	{RoleMobile, aliases("mobile", "ios", "android")},
	{RoleData, aliases("data engineer", "data engineering", "analytics engineer", "data analyst", "data platform")},
	{RoleML, aliases("machine learning", "ml engineer", "data scientist", "data science", "ai engineer", "applied scientist")},
	{RoleDevOps, aliases("devops", "site reliability", "sre", "platform engineer", "infrastructure engineer", "cloud engineer")},
	{RoleSecurity, aliases("security engineer", "security analyst", "appsec", "infosec", "cybersecurity")},
	{RoleQA, aliases("qa", "quality assurance", "test engineer", "sdet")},
	{RoleDesign, aliases("designer", "ux", "ui/ux", "product design")},
}

func aliases(words ...string) []alias {
	out := make([]alias, len(words))
	for i, w := range words {
		out[i] = alias{text: w}
	}
	return out
}

// rolesIn lists the role families mentioned at least minMentions times.
func rolesIn(t textIndex, minMentions int) []string {
	var roles []string
	for _, f := range roleFamilies {
		n := 0
		for _, a := range f.phrases {
			n += t.count(a)
		}
		if n >= minMentions {
			roles = append(roles, f.name)
		}
	}
	return roles
}

var (
	yearsClaim  = regexp.MustCompile(`(?i)\b(\d{1,2})\+?\s*(?:years?|yrs?)\b`)
	staffTitle  = regexp.MustCompile(`(?i)\b(?:staff|principal|distinguished|architect)\b`)
	seniorTitle = regexp.MustCompile(`(?i)\b(?:senior|sr\.?|lead)\s+\w*\s*(?:engineer|developer|scientist|designer|analyst)`)
	juniorTitle = regexp.MustCompile(`(?i)\b(?:junior|jr\.?|intern|entry[- ]level|graduate)\b`)
)

// InterpretResume reads a resume's plain text into a profile.
func InterpretResume(text string) ResumeProfile {
	t := newTextIndex(text)
	p := ResumeProfile{Skills: FindSkills(text), Roles: rolesIn(t, 2)}
	strengths := skillStrengths(text)
	for i := range p.Skills {
		if p.Skills[i].Strength = strengths[p.Skills[i].Name]; p.Skills[i].Strength == "" {
			p.Skills[i].Strength = StrengthNormal // context split a match apart; treat it as listed
		}
	}
	for _, m := range yearsClaim.FindAllStringSubmatch(text, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n <= 50 && n > p.YearsExperience {
			p.YearsExperience = n
		}
	}
	p.Seniority = seniorityOf(text, p.YearsExperience)
	p.Wording = wordingOf(text)
	return p
}

func seniorityOf(text string, years int) string {
	switch {
	case staffTitle.MatchString(text) || years >= 10:
		return "Staff+"
	case seniorTitle.MatchString(text) || years >= 5:
		return "Senior"
	case years >= 2:
		return "Mid"
	case juniorTitle.MatchString(text) || years > 0:
		return "Junior"
	}
	return ""
}
