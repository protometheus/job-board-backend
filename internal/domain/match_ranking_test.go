package domain

import (
	"strings"
	"testing"
)

// Ranking fixtures: made-up resumes and postings, checked for relative order
// and rough bands rather than exact scores, so policy tweaks can move numbers
// without breaking the test as long as the ranking still makes sense.

const (
	fixtureGoBackend = `Alex Example — Backend Engineer
6 years building backend services and APIs.

Experience
Backend Engineer, Example Payments (2021–present)
- Built payment services in Golang with PostgreSQL and Redis.
- Ran services on Kubernetes and Docker in AWS; gRPC between services.
- Kafka consumers for ledger events; CI/CD with GitHub Actions.
Software Engineer, Example Logistics (2018–2021)
- Backend APIs in Go and Python; REST APIs; Linux.

Skills: Go, PostgreSQL, Redis, Kubernetes, Docker, AWS, gRPC, Kafka, Python, Linux, Git`

	fixtureReactSenior = `Sam Sample — Senior Frontend Engineer
9 years building web applications; frontend lead for design systems.

Experience
Senior Frontend Engineer, Example Media (2019–present)
- Led the frontend rebuild in React and TypeScript with Next.js.
- Owned the frontend design system: CSS, Tailwind, accessibility.
- Testing with Jest and Cypress; GraphQL clients; Webpack builds.
Frontend Developer, Example Shop (2015–2019)
- JavaScript, HTML, CSS, Redux.

Skills: React, TypeScript, JavaScript, Next.js, Redux, CSS, HTML, Jest, Cypress, GraphQL, Figma`

	fixtureJuniorAnalyst = `Jordan Placeholder — Junior Data Analyst
1 year of experience in reporting and dashboards.

Experience
Junior Data Analyst, Example Retail (2025–present)
- SQL queries for weekly sales reports; dashboards in Tableau.
- Data cleaning in Python with Pandas; ad-hoc analysis for data analyst team.
Intern, Example Bank (2024)
- Power BI reports.

Skills: SQL, Tableau, Python, Pandas, Power BI`
)

var rankingJobs = map[string]Job{
	"goBackend": {Title: "Backend Engineer (Go)", Tags: []string{"golang", "postgresql"},
		Description: "Build payment APIs in Go on Kubernetes and AWS. You'll work with PostgreSQL, Redis and Kafka."},
	"javaBackend": {Title: "Backend Engineer", Tags: []string{"java"},
		Description: "Build services in Java with Spring Boot, MySQL and Azure. Experience with Kafka is a plus."},
	"react": {Title: "Senior Frontend Engineer", Tags: []string{"react", "typescript"},
		Description: "Build our web app in React, TypeScript and Next.js. CSS and Jest experience."},
	"analyst": {Title: "Data Analyst", Tags: []string{"sql"},
		Description: "Build dashboards in Tableau and Power BI. Write SQL and some Python."},
	"mlEngineer": {Title: "Machine Learning Engineer", Tags: []string{"pytorch"},
		Description: "Train models with PyTorch and TensorFlow; deploy on Kubernetes and GCP. Spark for features."},

	// Required vs preferred: the same skills, swapped between the sections.
	"goRequired": {Title: "Backend Engineer",
		Description: "Join our platform team.\n\nRequirements:\n• Go\n• PostgreSQL\n• Docker\n\nNice to have:\n• Rust\n• Elixir\n• Scala"},
	"goPreferred": {Title: "Backend Engineer",
		Description: "Join our platform team.\n\nRequirements:\n• Rust\n• Elixir\n• Scala\n\nNice to have:\n• Go\n• PostgreSQL\n• Docker"},
	// Company boilerplate naming skills the role doesn't need.
	"goWithAbout": {Title: "Backend Engineer",
		Description: "About us\nWe run Java, Spring Boot, Scala and Azure across many teams.\n\nWhat you'll need\n• Go\n• PostgreSQL\n• Kubernetes\n\nBenefits\n• Learning budget for Terraform and Snowflake courses\n\nWe are an equal opportunity employer."},
	// Level and years: the analyst posting's skills at other levels.
	"staffAnalyst": {Title: "Staff Data Analyst", Tags: []string{"sql"},
		Description: "Build dashboards in Tableau and Power BI. Write SQL and some Python."},
	"seniorAnalyst": {Title: "Senior Data Analyst", Tags: []string{"sql"},
		Description: "Build dashboards for the business.\n\nQualifications:\n• 5+ years of SQL\n• Tableau and Power BI\n• Python"},
	// Substitutes: the Go posting with MySQL, GCP and RabbitMQ in place of
	// PostgreSQL, AWS and Kafka.
	"goSubstitutes": {Title: "Backend Engineer (Go)", Tags: []string{"golang", "mysql"},
		Description: "Build payment APIs in Go on Kubernetes and GCP. You'll work with MySQL, Redis and RabbitMQ."},
	"juniorReact": {Title: "Junior Frontend Developer", Tags: []string{"react", "typescript"},
		Description: "Build our web app in React, TypeScript and Next.js. CSS and Jest experience."},
}

func rankingResumes() map[string]ResumeProfile {
	// The Go resume with Kafka and Redis moved out of its experience: Kafka
	// only under "Familiar with", Redis only in the skills list.
	faint := strings.NewReplacer("- Kafka consumers for ledger events; CI/CD", "- Ledger events; CI/CD",
		" with PostgreSQL and Redis.", " with PostgreSQL.", "Kafka, Python", "Python").Replace(fixtureGoBackend) +
		"\nFamiliar with: Kafka"
	return map[string]ResumeProfile{
		"goBackend":     InterpretResume(fixtureGoBackend),
		"goFaint":       InterpretResume(faint),
		"reactSenior":   InterpretResume(fixtureReactSenior),
		"juniorAnalyst": InterpretResume(fixtureJuniorAnalyst),
	}
}

func rankScore(t *testing.T, p ResumeProfile, jobKey string) int {
	t.Helper()
	j, found := rankingJobs[jobKey]
	if !found {
		t.Fatalf("no job %q", jobKey)
	}
	m, ok := MatchJob(j, p)
	if !ok {
		t.Fatalf("job %q not scored", jobKey)
	}
	return m.Score
}

func TestMatchRankingOrder(t *testing.T) {
	resumes := rankingResumes()
	cases := []struct{ resume, better, worse string }{
		{"goBackend", "goBackend", "javaBackend"},
		{"goBackend", "goBackend", "react"},
		{"goBackend", "javaBackend", "react"},
		{"reactSenior", "react", "goBackend"},
		{"reactSenior", "react", "analyst"},
		{"juniorAnalyst", "analyst", "mlEngineer"},
		{"juniorAnalyst", "analyst", "goBackend"},
		// Fixed by sections and level fit (equal or reversed before).
		{"goBackend", "goRequired", "goPreferred"},
		{"goBackend", "goWithAbout", "javaBackend"},
		{"juniorAnalyst", "analyst", "staffAnalyst"},
		{"juniorAnalyst", "analyst", "seniorAnalyst"},
		{"reactSenior", "react", "juniorReact"},
		// Substitute credit: a near-match beats unrelated jobs but not the exact one.
		{"goBackend", "goBackend", "goSubstitutes"},
		{"goBackend", "goSubstitutes", "javaBackend"},
		{"goBackend", "goSubstitutes", "react"},
	}
	for _, c := range cases {
		p := resumes[c.resume]
		b, w := rankScore(t, p, c.better), rankScore(t, p, c.worse)
		t.Logf("%s: %s %d, %s %d", c.resume, c.better, b, c.worse, w)
		if b <= w {
			t.Errorf("%s: %s (%d) should score above %s (%d)", c.resume, c.better, b, c.worse, w)
		}
	}
}

func TestMatchRankingBands(t *testing.T) {
	resumes := rankingResumes()
	cases := []struct {
		resume, job string
		min, max    int
	}{
		{"goBackend", "goBackend", 85, 100},
		{"goBackend", "react", 0, 25},
		{"reactSenior", "react", 85, 100},
		{"reactSenior", "analyst", 0, 25},
		{"juniorAnalyst", "analyst", 75, 100},
		{"juniorAnalyst", "react", 0, 20},
		// Fixed by sections and level fit.
		{"goBackend", "goRequired", 70, 100},
		{"goBackend", "goPreferred", 0, 45},
		{"goBackend", "goWithAbout", 85, 100},
		{"juniorAnalyst", "staffAnalyst", 75, 95},
		// Substitutes earn half credit; implied skills (Next.js → React) full.
		{"goBackend", "goSubstitutes", 60, 84},
		{"goBackend", "javaBackend", 20, 50},
		{"goFaint", "goBackend", 80, 96},
	}
	for _, c := range cases {
		s := rankScore(t, resumes[c.resume], c.job)
		t.Logf("%s on %s: %d", c.resume, c.job, s)
		if s < c.min || s > c.max {
			t.Errorf("%s on %s: score %d, want %d–%d", c.resume, c.job, s, c.min, c.max)
		}
	}
}

// A skill used in experience counts more than one only listed, and much more
// than one the resume is only familiar with.
func TestMatchRankingStrength(t *testing.T) {
	resumes := rankingResumes()
	strong, faint := resumes["goBackend"], resumes["goFaint"]
	for _, c := range []struct{ name, want string }{{"Kafka", StrengthWeak}, {"Redis", StrengthNormal}, {"Go", StrengthStrong}} {
		for _, s := range faint.Skills {
			if s.Name == c.name && s.Strength != c.want {
				t.Errorf("faint resume: %s is %s, want %s", c.name, s.Strength, c.want)
			}
		}
	}
	s, f := rankScore(t, strong, "goBackend"), rankScore(t, faint, "goBackend")
	t.Logf("goBackend: experience %d, familiar-with %d", s, f)
	if s <= f {
		t.Errorf("experience resume (%d) should score above the familiar-with one (%d)", s, f)
	}
}
