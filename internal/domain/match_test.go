package domain

import (
	"reflect"
	"testing"
)

func profileWith(roles []string, skills ...string) ResumeProfile {
	p := ResumeProfile{Roles: roles}
	for _, s := range skills {
		p.Skills = append(p.Skills, SkillHit{Name: s, Mentions: 1})
	}
	return p
}

func TestMatchJobScores(t *testing.T) {
	job := Job{Title: "Senior Backend Engineer (Go)", Tags: []string{"kubernetes"},
		Description: "You will build services with PostgreSQL and AWS."}

	full := profileWith([]string{RoleBackend}, "Go", "Kubernetes", "PostgreSQL", "AWS")
	if m, ok := MatchJob(job, full); !ok || m.Score != 100 || len(m.Missing) != 0 {
		t.Errorf("full match = %+v, %v", m, ok)
	}

	none := profileWith([]string{RoleDesign}, "Figma")
	if m, ok := MatchJob(job, none); !ok || m.Score != 0 || len(m.Matched) != 0 {
		t.Errorf("no match = %+v, %v", m, ok)
	}

	// Key skills (title/tags) weigh 2, description skills 1: total weight 6.
	keyOnly := profileWith([]string{RoleBackend}, "Go", "Kubernetes")
	descOnly := profileWith([]string{RoleBackend}, "PostgreSQL", "AWS")
	mk, _ := MatchJob(job, keyOnly)
	md, _ := MatchJob(job, descOnly)
	if mk.Score != 72 || md.Score != 43 { // 85*4/6+15 = 71.7; 85*2/6+15 = 43.3
		t.Errorf("key-only %d, desc-only %d", mk.Score, md.Score)
	}
	if !reflect.DeepEqual(mk.Matched, []string{"Go", "Kubernetes"}) || !reflect.DeepEqual(mk.Missing, []string{"AWS", "PostgreSQL"}) {
		t.Errorf("matched %v missing %v", mk.Matched, mk.Missing)
	}
}

func TestMatchJobRoleFit(t *testing.T) {
	job := Job{Title: "Frontend Engineer", Description: "React, TypeScript and CSS."}
	skills := []string{"React", "TypeScript", "CSS"}
	cases := []struct {
		roles []string
		want  int
	}{
		{[]string{RoleFrontend}, 100},
		{[]string{RoleFull}, 100},   // full-stack covers frontend
		{[]string{RoleBackend}, 85}, // known and different
		{nil, 100},                  // unknown: role fit follows coverage
	}
	for _, c := range cases {
		if m, _ := MatchJob(job, profileWith(c.roles, skills...)); m.Score != c.want {
			t.Errorf("roles %v: score %d, want %d", c.roles, m.Score, c.want)
		}
	}
}

func TestMatchJobTooFewSkills(t *testing.T) {
	if _, ok := MatchJob(Job{Title: "Software Engineer", Description: "Python wanted."}, profileWith(nil, "Python")); ok {
		t.Error("a job naming one skill should not be scored")
	}
}

func TestMatchScoreBounds(t *testing.T) {
	job := Job{Title: "Data Engineer", Description: "Spark, Airflow, dbt, SQL, Python, Snowflake, AWS"}
	for _, p := range []ResumeProfile{{}, profileWith(nil, "Python"), InterpretResume(sampleResume)} {
		if m, ok := MatchJob(job, p); !ok || m.Score < 0 || m.Score > 100 {
			t.Errorf("score out of range: %+v %v", m, ok)
		}
	}
}

func TestHeadingKind(t *testing.T) {
	cases := []struct {
		line string
		kind sectionKind
		ok   bool
	}{
		{"Requirements:", sectionRequired, true},
		{"**What you’ll need**", sectionRequired, true},
		{"Minimum Qualifications", sectionRequired, true},
		{"Preferred Qualifications", sectionPreferred, true},
		{"Nice to have", sectionPreferred, true},
		{"Bonus points:", sectionPreferred, true},
		{"## Benefits", sectionSkip, true},
		{"About us", sectionSkip, true},
		{"Example Corp is an equal opportunity employer and values diversity of all kinds in its teams.", sectionSkip, true},
		{"Responsibilities:", sectionPlain, true},
		{"• Must have Go experience", 0, false},
		{"About the role", 0, false},
		{"Experience with Rust is a bonus", 0, false},
		{"We offer great benefits", 0, false},
		{"Perks & Benefits", sectionSkip, true},
		{"What we offer in benefits:", sectionSkip, true},
		{"You will build services in Go with PostgreSQL and Kafka every day.", 0, false},
	}
	for _, c := range cases {
		if k, ok := headingKind(c.line); ok != c.ok || (ok && k != c.kind) {
			t.Errorf("%q: kind %d ok %v, want %d %v", c.line, k, ok, c.kind, c.ok)
		}
	}
}

func TestMatchJobSections(t *testing.T) {
	job := Job{Title: "Backend Engineer", Description: "We build payments.\n\nRequirements:\n• 5+ years with Go\nFintech experience is a bonus\n• PostgreSQL\n\n" +
		"Nice to have:\n• Kafka\n• Go tooling\n\nBenefits\n• Terraform training\n\nResponsibilities:\n• Docker"}
	m, ok := MatchJob(job, profileWith([]string{RoleBackend}, "Go", "Kafka"))
	if !ok {
		t.Fatal("not scored")
	}
	// Go and PostgreSQL 1.5, Docker 1, Kafka 0.5; Terraform skipped. 2/4.5 coverage.
	if m.Score != 53 { // 85*2/4.5 + 15 = 52.8
		t.Errorf("score %d", m.Score)
	}
	if !reflect.DeepEqual(m.Missing, []string{"PostgreSQL", "Docker"}) || !reflect.DeepEqual(m.Matched, []string{"Go", "Kafka"}) {
		t.Errorf("matched %v missing %v", m.Matched, m.Missing)
	}
	if !reflect.DeepEqual(m.Required, []string{"Go", "PostgreSQL"}) || !reflect.DeepEqual(m.Preferred, []string{"Kafka"}) {
		t.Errorf("required %v preferred %v", m.Required, m.Preferred)
	}
	if m.YearsRequired != 5 || m.Level != "" {
		t.Errorf("years %d level %q", m.YearsRequired, m.Level)
	}
}

func TestMatchJobLevelFit(t *testing.T) {
	desc := "React, TypeScript and CSS.\n\nRequirements:\n• 6+ years building web apps"
	skills := []string{"React", "TypeScript", "CSS"}
	cases := []struct {
		title, seniority string
		years            int
		level            string
		score            int
	}{
		{"Senior Frontend Engineer", "Senior", 7, LevelMatch, 100},
		{"Staff Frontend Engineer", "Senior", 7, LevelAbove, 100}, // one level: no penalty
		{"Staff Frontend Engineer", "Junior", 1, LevelAbove, 90},  // three levels; 5 years short doesn't count
		{"Junior Frontend Developer", "Senior", 7, LevelBelow, 90},
		{"Frontend Engineer", "Junior", 0, "", 100}, // no title level, no resume years: unknown
		{"Frontend Engineer", "Mid", 1, "", 100},    // years short by 5: informational only
	}
	for _, c := range cases {
		p := profileWith([]string{RoleFrontend}, skills...)
		p.Seniority, p.YearsExperience = c.seniority, c.years
		m, _ := MatchJob(Job{Title: c.title, Description: desc}, p)
		if m.Level != c.level || m.Score != c.score || m.YearsRequired != 6 {
			t.Errorf("%s / %s %dy: level %q score %d years %d, want %q %d 6", c.title, c.seniority, c.years, m.Level, m.Score, m.YearsRequired, c.level, c.score)
		}
	}
}

func TestRelatedSkillsAreCatalogSkills(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range substituteGroups {
		for _, n := range g {
			if _, ok := CatalogSkill(n); !ok {
				t.Errorf("substitute %q is not a catalog skill", n)
			}
			if seen[n] {
				t.Errorf("%q is in two substitute groups", n)
			}
			seen[n] = true
		}
	}
	for k, vs := range impliedSkills {
		for _, n := range append([]string{k}, vs...) {
			if _, ok := CatalogSkill(n); !ok {
				t.Errorf("implied skill %q is not a catalog skill", n)
			}
		}
	}
}

func TestMatchJobRelated(t *testing.T) {
	job := Job{Title: "Backend Engineer", Description: "Requirements:\n• Go\n• MySQL\n• GCP"}
	sub := profileWith([]string{RoleBackend}, "Go", "PostgreSQL", "AWS")
	m, _ := MatchJob(job, sub)
	want := []RelatedSkill{{"GCP", "AWS"}, {"MySQL", "PostgreSQL"}}
	if m.Score != 72 || !reflect.DeepEqual(m.Matched, []string{"Go"}) || !reflect.DeepEqual(m.Missing, []string{"GCP", "MySQL"}) ||
		!reflect.DeepEqual(m.Related, want) { // 85*(1.5+0.75+0.75)/4.5+15 = 71.7
		t.Errorf("substitutes: %+v", m)
	}
	if m, _ := MatchJob(job, profileWith([]string{RoleBackend}, "Go")); m.Score != 43 || len(m.Related) != 0 {
		t.Errorf("without substitutes: %+v", m)
	}

	front := Job{Title: "Frontend Engineer", Description: "React and JavaScript."}
	if m, _ := MatchJob(front, profileWith([]string{RoleFrontend}, "Next.js", "TypeScript")); m.Score != 100 ||
		!reflect.DeepEqual(m.Matched, []string{"JavaScript", "React"}) {
		t.Errorf("implied: %+v", m)
	}
	// Implied skills don't act as substitutes: Next.js implies React, not Vue.
	vue := Job{Title: "Frontend Engineer", Description: "Vue and JavaScript."}
	if m, _ := MatchJob(vue, profileWith(nil, "Next.js", "JavaScript")); len(m.Related) != 0 {
		t.Errorf("implied substitute: %+v", m.Related)
	}
}

func TestMatchJobStrength(t *testing.T) {
	job := Job{Title: "Backend Engineer", Description: "Go and PostgreSQL."}
	at := func(strength string) int {
		p := ResumeProfile{Skills: []SkillHit{{Name: "Go", Strength: strength}, {Name: "PostgreSQL", Strength: strength}}}
		m, _ := MatchJob(job, p)
		return m.Score
	}
	if s, n, w, old := at(StrengthStrong), at(StrengthNormal), at(StrengthWeak), at(""); s != 100 || n != 100 || w != 60 || old != 100 {
		t.Errorf("strong %d, normal %d, weak %d, unset %d", s, n, w, old)
	}
}
