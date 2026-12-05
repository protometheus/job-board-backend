package domain

import (
	"strings"
	"testing"
)

const atsResume = `Sam Example
Austin, TX · sam@example.com · (512) 555-0142 · linkedin.com/in/samexample · github.com/samexample

Summary
Backend engineer with 7 years building Go services.

Experience
Acme Corp — Senior Backend Engineer          Jan 2021 – Present
• Cut p99 latency 40% by redesigning the cache layer in Go and Redis.
• Led 5 engineers migrating 30 services to Kubernetes on AWS.
• Saved $120k a year by moving batch jobs to spot instances.
Initech — Software Engineer                  Mar 2017 – Dec 2020
• Built REST APIs in Python and PostgreSQL serving 2M users.

Education
B.S. Computer Science, State University      2013 - 2017

Skills
Go, Python, PostgreSQL, Redis, Kubernetes, Docker, AWS, Terraform, gRPC, CI/CD
`

func statusOf(r ATSReport, id string) string {
	for _, c := range r.Checks {
		if c.ID == id {
			return c.Status
		}
	}
	return ""
}

func TestAnalyzeATSStrongResume(t *testing.T) {
	r, view := AnalyzeATS(atsResume, DocFacts{Format: "pdf", Pages: 1}, 10)
	for _, id := range []string{"readable", "email", "phone", "links", "sections", "quantified", "keywords", "symbols", "pages"} {
		if s := statusOf(r, id); s != ATSPass {
			t.Errorf("%s = %s, want pass (%+v)", id, s, r.Checks)
		}
	}
	// Mixed "Jan 2021" and "2013 - 2017" formats, and a short resume, are warnings.
	if statusOf(r, "dates") != ATSWarn || r.Stats.DateRanges != 3 || statusOf(r, "length") != ATSWarn {
		t.Errorf("dates %s (%d ranges), length %s", statusOf(r, "dates"), r.Stats.DateRanges, statusOf(r, "length"))
	}
	want := map[string]string{"Name": "Sam Example", "Email": "sam@example.com", "Phone": "(512) 555-0142",
		"Location": "Austin, TX", "LinkedIn": "linkedin.com/in/samexample", "GitHub": "github.com/samexample"}
	for k, v := range want {
		if view.Contact[k] != v {
			t.Errorf("contact %s = %q, want %q", k, view.Contact[k], v)
		}
	}
	for _, f := range r.Contact {
		if f.Found != (want[f.Label] != "") {
			t.Errorf("field %s found=%v", f.Label, f.Found)
		}
	}
	for _, s := range r.Sections {
		if s.Found != (s.Name != "Projects" && s.Name != "Certifications") {
			t.Errorf("section %s found=%v", s.Name, s.Found)
		}
	}
	if r.Stats.Bullets != 4 || r.Stats.Quantified != 4 || r.Stats.Pages != 1 {
		t.Errorf("stats %+v", r.Stats)
	}
	if r.Score < 80 || r.Score > 100 {
		t.Errorf("score %d", r.Score)
	}
	if !strings.HasPrefix(view.Text, "Sam Example\nAustin, TX") {
		t.Errorf("view text %q", view.Text[:40])
	}
	// The stored report carries no contact values.
	if strings.Contains(strings.ToLower(strings.Join(r.checkDetails(), " ")), "example") {
		t.Error("report leaked a contact value")
	}
}

func (r ATSReport) checkDetails() []string {
	var out []string
	for _, c := range r.Checks {
		out = append(out, c.Detail)
	}
	return out
}

func TestAnalyzeATSWeakResume(t *testing.T) {
	text := " Projects\nI like Go.\n\n\n\n\n   \nGo Python"
	r, view := AnalyzeATS(text, DocFacts{Format: "docx", Tables: 2, MultiColumn: true, HeaderFooterText: "Sam · sam@example.com"}, 2)
	wants := map[string]string{"readable": ATSFail, "email": ATSFail, "phone": ATSWarn, "links": ATSWarn,
		"sections": ATSFail, "dates": ATSWarn, "keywords": ATSFail, "symbols": ATSWarn, "layout": ATSWarn, "header": ATSFail}
	for id, want := range wants {
		if got := statusOf(r, id); got != want {
			t.Errorf("%s = %s, want %s", id, got, want)
		}
	}
	if strings.Contains(view.Text, "\n\n\n") {
		t.Errorf("blank runs not collapsed: %q", view.Text)
	}
	if r.Score > 30 {
		t.Errorf("score %d for a weak resume", r.Score)
	}
}

func TestATSSectionsAndDates(t *testing.T) {
	text := "WORK EXPERIENCE\nEducation:\nSkills: Go, Rust\nTechnical Skills and the rest of a long sentence\n03/2019 - 05/2021\n06/2021 to present"
	r, _ := AnalyzeATS(text, DocFacts{Format: "txt"}, 2)
	found := map[string]bool{}
	for _, s := range r.Sections {
		found[s.Name] = s.Found
	}
	if !found["Experience"] || !found["Education"] || !found["Skills"] || found["Summary"] {
		t.Errorf("sections %+v", r.Sections)
	}
	if r.Stats.DateRanges != 2 || statusOf(r, "dates") != ATSPass {
		t.Errorf("dates %d %s", r.Stats.DateRanges, statusOf(r, "dates"))
	}
	if _, view := AnalyzeATS(text, DocFacts{}, 0); view.Contact["Phone"] != "" {
		t.Errorf("a date range was read as a phone: %q", view.Contact["Phone"])
	}
}

func TestATSScoreMath(t *testing.T) {
	checks := []ATSCheck{{Status: ATSPass}, {Status: ATSWarn}, {Status: ATSFail}, {Status: ATSPass}}
	if got := atsScore(checks); got != 63 { // (2 + 0.5) / 4 = 62.5
		t.Fatalf("score %d", got)
	}
}

func TestATSMarkdownAndPages(t *testing.T) {
	r, _ := AnalyzeATS(atsResume, DocFacts{Format: "md", MarkdownMarks: 4}, 10)
	if statusOf(r, "format") != ATSWarn {
		t.Error("markdown symbols should warn")
	}
	r, _ = AnalyzeATS(atsResume, DocFacts{Format: "pdf", Pages: 4}, 10)
	if statusOf(r, "pages") != ATSWarn {
		t.Error("4 pages should warn")
	}
}

func TestATSWithSkillCount(t *testing.T) {
	r := ATSReport{Checks: []ATSCheck{
		{ID: "email", Status: ATSPass}, {ID: "keywords", Status: ATSFail}, {ID: "phone", Status: ATSWarn}, {ID: "dates", Status: ATSPass},
	}}
	r.Score = atsScore(r.Checks)
	up := r.WithSkillCount(9)
	if up.Checks[1].Status != ATSPass || up.Checks[1].Detail != "9 recognized skills." || up.Score <= r.Score {
		t.Fatalf("keywords %+v, score %d → %d", up.Checks[1], r.Score, up.Score)
	}
	if r.Checks[1].Status != ATSFail {
		t.Error("the original report must not change")
	}
	if up.Checks[0] != r.Checks[0] || up.Checks[2] != r.Checks[2] {
		t.Error("checks that read the text stay as they were")
	}
	if got := r.WithSkillCount(4).Checks[1].Status; got != ATSWarn {
		t.Errorf("4 skills: %s, want warn", got)
	}
	if empty := (ATSReport{Score: 0}).WithSkillCount(9); len(empty.Checks) != 0 || empty.Score != 0 {
		t.Error("a report without checks stays empty")
	}
}
