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
