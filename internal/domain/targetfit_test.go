package domain

import (
	"strings"
	"testing"
)

func reqByLabel(r TargetReport, label string) (TargetRequirement, bool) {
	for _, q := range r.Requirements {
		if q.Label == label {
			return q, true
		}
	}
	return TargetRequirement{}, false
}

func TestRoleProfilesUseCatalogSkills(t *testing.T) {
	known := map[string]bool{}
	for _, s := range skillCatalog {
		known[s.name] = true
	}
	for role, p := range roleProfiles {
		for _, req := range append(append([]roleReq{}, p.core...), p.common...) {
			for _, s := range req.anyOf {
				if !known[s] {
					t.Errorf("%s: %q is not in the skill catalog", role, s)
				}
			}
		}
	}
}

func TestAnalyzeTargetBackendFit(t *testing.T) {
	p := InterpretResume(atsResume)
	r := AnalyzeTarget("  Senior   Backend Engineer ", atsResume, p)
	if !r.Recognized || r.Title != "Senior Backend Engineer" || r.Seniority != "Senior" || strings.Join(r.Roles, ",") != RoleBackend {
		t.Fatalf("report %+v", r)
	}
	lang, _ := reqByLabel(r, "A backend language")
	if !lang.Met || lang.Kind != ReqCore || strings.Join(lang.Have, ",") != "Go,Python" {
		t.Errorf("backend language %+v", lang)
	}
	if q, _ := reqByLabel(r, "Senior level (5+ years)"); !q.Met {
		t.Errorf("7 years should meet Senior: %+v", q)
	}
	if q, _ := reqByLabel(r, "Role named in resume"); !q.Met {
		t.Error("the resume says Backend")
	}
	if r.Score < 75 {
		t.Errorf("score %d for a strong backend resume", r.Score)
	}
	// Strong resumes still get the remaining nice-to-haves, at low priority.
	last := r.Suggestions[len(r.Suggestions)-1]
	if last.Priority != PriorityLow {
		t.Errorf("suggestions %+v", r.Suggestions)
	}
}

func TestAnalyzeTargetGaps(t *testing.T) {
	text := "Python developer. 2 years building Django apps on PostgreSQL."
	p := InterpretResume(text)
	r := AnalyzeTarget("Senior React Engineer", text, p)
	if strings.Join(r.Roles, ",") != RoleGeneric {
		t.Errorf("roles %v", r.Roles)
	}
	react, ok := reqByLabel(r, "React")
	if !ok || react.Kind != ReqTitle || react.Met {
		t.Fatalf("React must be a missing title requirement: %+v", react)
	}
	if r.Suggestions[0].Priority != PriorityHigh || r.Suggestions[0].Title != "Add React" {
		t.Errorf("first suggestion %+v", r.Suggestions[0])
	}
	var seniority *TargetSuggestion
	for i, s := range r.Suggestions {
		if strings.HasPrefix(s.Title, "Show Senior") {
			seniority = &r.Suggestions[i]
		}
	}
	if seniority == nil || !strings.Contains(seniority.Detail, "shows 2 years") {
		t.Errorf("seniority advice missing: %+v", r.Suggestions)
	}
	if r.Score > 60 {
		t.Errorf("score %d for a weak fit", r.Score)
	}
	for i := 1; i < len(r.Suggestions); i++ {
		if rank(r.Suggestions[i].Priority) < rank(r.Suggestions[i-1].Priority) {
			t.Errorf("suggestions out of priority order: %+v", r.Suggestions)
		}
	}
}

func rank(p string) int { return map[string]int{PriorityHigh: 0, PriorityMedium: 1, PriorityLow: 2}[p] }

func TestAnalyzeTargetWordingAndMissingCore(t *testing.T) {
	text := "Engineer. I build things with Python and AWS."
	r := AnalyzeTarget("Frontend Developer", text, InterpretResume(text))
	if q, _ := reqByLabel(r, "Role named in resume"); q.Met {
		t.Error("the resume never says frontend")
	}
	fw, _ := reqByLabel(r, "A frontend framework")
	if fw.Met || strings.Join(fw.Options, ",") != "React,Vue,Angular,Svelte" {
		t.Errorf("framework %+v", fw)
	}
	found := false
	for _, s := range r.Suggestions {
		if s.Title == "Add a frontend framework" && strings.Contains(s.Detail, "React, Vue, Angular or Svelte") {
			found = true
		}
	}
	if !found {
		t.Errorf("suggestions %+v", r.Suggestions)
	}
}

func TestAnalyzeTargetUnrecognized(t *testing.T) {
	r := AnalyzeTarget("Barista", atsResume, InterpretResume(atsResume))
	if r.Recognized || r.Score != 0 || len(r.Suggestions) != 1 || len(r.Requirements) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestGenericWordingNeedsTheTitle(t *testing.T) {
	if wordingMet("Senior Software Engineer", []string{RoleGeneric}, "Engineer who builds software in Go.") {
		t.Error("scattered words must not count as the title")
	}
	if !wordingMet("Senior Software Engineer II", []string{RoleGeneric}, "SOFTWARE ENGINEER at Acme, 2019 - 2024") {
		t.Error("the title without level words should count")
	}
	if titleSeniority("Associate Architect") == "Junior" {
		t.Error("associate is not a junior marker")
	}
}

func TestStaffAdviceWording(t *testing.T) {
	if s := seniorityAdvice("Staff+", ResumeProfile{YearsExperience: 7}); s.Title != "Show Staff-level experience" || !strings.Contains(s.Detail, "8+ years") {
		t.Fatalf("%+v", s)
	}
}

func TestTitleSeniorityAndHelpers(t *testing.T) {
	for title, want := range map[string]string{"Staff Engineer": "Staff+", "Sr. Data Engineer": "Senior", "Junior Developer": "Junior",
		"Software Engineer II": "Mid", "Backend Engineer": "", "Lead ML Engineer": "Senior"} {
		if got := titleSeniority(title); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
	if orList([]string{"A", "B", "C"}) != "A, B or C" || lowerFirst("A SQL database") != "a SQL database" || lowerFirst("CI/CD") != "CI/CD" || lowerFirst("JavaScript or TypeScript") != "JavaScript or TypeScript" {
		t.Error("helpers")
	}
}
