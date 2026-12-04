package domain

import (
	"reflect"
	"testing"
)

const sampleResume = `Jane Doe — Senior Backend Engineer
8 years building backend services in Go and Python.

Skills: Golang, Python, PostgreSQL, Kubernetes (k8s), AWS, Docker, gRPC, CI/CD, React

Experience
Acme — Senior Software Engineer (backend)
- Built Go microservices on AWS EKS with Terraform-free deploys.
- Led the go-to-market launch tooling; Go To Market dashboards.
`

func skillNames(hits []SkillHit) []string {
	names := make([]string, len(hits))
	for i, h := range hits {
		names[i] = h.Name
	}
	return names
}

func TestFindSkills(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"Golang and k8s on AWS", []string{"AWS", "Go", "Kubernetes"}},
		{"We use Go, Rust and C++.", []string{"C++", "Go", "Rust"}},
		{"Let's Go To Market. go-to-market. Ready, set, go to work.", nil},
		{"JavaScript only", []string{"JavaScript"}},                  // not Java
		{"ASP.NET and C# on Azure", []string{".NET", "Azure", "C#"}}, // ".net" inside "asp.net" still counts
		{"react quickly to incidents", nil},                          // "=React" is case-sensitive
		{"React and React Native apps", []string{"React", "React Native"}},
		{"mysql, not sql server", []string{"MySQL", "SQL"}},
		{"Node.js / nodejs services", []string{"Node.js"}},
	}
	for _, c := range cases {
		got := skillNames(FindSkills(c.text))
		gotSet, wantSet := setOf(got...), setOf(c.want...)
		if !reflect.DeepEqual(gotSet, wantSet) {
			t.Errorf("FindSkills(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestFindSkillsOrdersByMentions(t *testing.T) {
	got := FindSkills("Python, Python, python and Go/Golang. AWS.")
	if got[0].Name != "Python" || got[0].Mentions != 3 || got[1].Name != "Go" || got[1].Mentions != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestInterpretResume(t *testing.T) {
	p := InterpretResume(sampleResume)
	for _, s := range []string{"Go", "Python", "PostgreSQL", "Kubernetes", "AWS", "Docker", "gRPC", "CI/CD", "React", "Microservices"} {
		if !p.HasSkill(s) {
			t.Errorf("missing skill %s in %v", s, skillNames(p.Skills))
		}
	}
	if !p.HasSkill("Terraform") { // "Terraform-free" still names the tool
		t.Errorf("expected Terraform")
	}
	if !reflect.DeepEqual(p.Roles, []string{RoleBackend}) {
		t.Errorf("roles = %v, want [Backend]", p.Roles)
	}
	if p.YearsExperience != 8 || p.Seniority != "Senior" {
		t.Errorf("years/seniority = %d/%q", p.YearsExperience, p.Seniority)
	}
}

func TestInterpretResumeEmpty(t *testing.T) {
	p := InterpretResume("Gardening, cooking and hiking.")
	if len(p.Skills) != 0 || len(p.Roles) != 0 || p.YearsExperience != 0 || p.Seniority != "" {
		t.Fatalf("got %+v", p)
	}
}

func TestSeniority(t *testing.T) {
	cases := map[string]string{
		"Principal Engineer":          "Staff+",
		"12 years of experience":      "Staff+",
		"Sr. Software Engineer":       "Senior",
		"3 yrs in industry":           "Mid",
		"Software Engineering Intern": "Junior",
		"Built things":                "",
	}
	for text, want := range cases {
		if got := InterpretResume(text).Seniority; got != want {
			t.Errorf("%q: seniority %q, want %q", text, got, want)
		}
	}
}
