package domain

import (
	"math"
	"sort"
	"strings"
)

// Resume-to-job match policy: a 0–100 score for how well a resume's skills
// cover what a job asks for.
//
//   - The job's skills come from its title, tags and description. Skills in the
//     title or tags weigh 2, description-only skills weigh 1.
//   - Skill coverage is the weighted share of the job's skills the resume has.
//   - Role fit is 1 when the job title's role family is one the resume shows,
//     0 when both are known and differ, and equals coverage when either is
//     unknown (so a missing signal neither helps nor hurts).
//   - Score = 85% coverage + 15% role fit, rounded.
//
// A job naming fewer than minJobSkills catalog skills gets no score: there
// isn't enough to judge, and 0 would be misleading.

const (
	minJobSkills  = 2
	coverageShare = 0.85
	keySkillScale = 2
)

// Match is how a resume fits one job.
type Match struct {
	Score   int      // 0–100
	Matched []string // job skills the resume has, most important first
	Missing []string // job skills the resume lacks, most important first
}

type jobSkill struct {
	name   string
	weight int
}

// jobSkills lists the catalog skills in a job, key skills (title or tags) first.
func jobSkills(j Job) []jobSkill {
	key := map[string]bool{}
	for _, h := range FindSkills(j.Title + "\n" + strings.Join(j.Tags, ", ")) {
		key[h.Name] = true
	}
	var out []jobSkill
	for _, h := range FindSkills(j.Title + "\n" + strings.Join(j.Tags, ", ") + "\n" + j.Description) {
		w := 1
		if key[h.Name] {
			w = keySkillScale
		}
		out = append(out, jobSkill{name: h.Name, weight: w})
	}
	sort.SliceStable(out, func(i, k int) bool { return out[i].weight > out[k].weight })
	return out
}

// MatchJob scores a job against a resume profile. ok is false when the job
// names too few skills to judge.
func MatchJob(j Job, p ResumeProfile) (m Match, ok bool) {
	skills := jobSkills(j)
	if len(skills) < minJobSkills {
		return Match{}, false
	}
	m = Match{Matched: []string{}, Missing: []string{}}
	have, total := 0, 0
	for _, s := range skills {
		total += s.weight
		if p.HasSkill(s.name) {
			have += s.weight
			m.Matched = append(m.Matched, s.name)
		} else {
			m.Missing = append(m.Missing, s.name)
		}
	}
	coverage := float64(have) / float64(total)
	fit := roleFit(rolesIn(newTextIndex(j.Title), 1), p.Roles, coverage)
	m.Score = int(math.Round(100 * (coverageShare*coverage + (1-coverageShare)*fit)))
	return m, true
}

func roleFit(jobRoles, resumeRoles []string, coverage float64) float64 {
	if len(jobRoles) == 0 || len(resumeRoles) == 0 {
		return coverage
	}
	has := setOf(resumeRoles...)
	if has[RoleFull] {
		has[RoleBackend], has[RoleFrontend] = true, true
	}
	if has[RoleBackend] && has[RoleFrontend] {
		has[RoleFull] = true
	}
	for _, r := range jobRoles {
		if has[r] {
			return 1
		}
	}
	return 0
}
