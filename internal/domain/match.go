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
//     title or tags weigh keySkillScale (2); description skills weigh by the
//     section they're in (see the job description sections policy in
//     jobsections.go): required 1.5, unlabeled 1, preferred 0.5, and about /
//     benefits / EEO sections not at all. Without headings every description
//     skill weighs 1.
//   - Skill coverage is the weighted share of the job's skills the resume
//     covers. A skill the resume has, or has by implication (Next.js → React;
//     see the related skills policy in skills.go), earns its weight times the
//     resume skill's strength credit (strong 1, normal 0.85, weak 0.5; see
//     skillstrength.go) and is matched. A missing skill with a substitute on
//     the resume (MySQL for PostgreSQL) earns substituteCredit (0.5) of its
//     weight times the substitute's strength credit; it stays missing and is
//     also listed as related, with the resume skill it came through.
//   - Role fit is 1 when the job title's role family is one the resume shows,
//     0 when both are known and differ, and equals coverage when either is
//     unknown (so a missing signal neither helps nor hurts).
//   - Score = 85% coverage + 15% role fit, rounded, minus the level penalties.
//   - Level fit compares the level in the job title (titleSeniority, the same
//     detection as the level filter) with the resume's Seniority. A gap of
//     levelGapMin or more levels, either way, costs levelGapPenalty points.
//   - Years fit: when a required section asks for "N+ years" and the resume
//     claims fewer by yearsShortfallMin or more, the score loses
//     yearsShortfallPenalty points.
//   - Either signal unknown on either side (no level word in the title, no
//     resume seniority, no years stated) means no adjustment. The score never
//     drops below 0.
//
// A job naming fewer than minJobSkills catalog skills gets no score: there
// isn't enough to judge, and 0 would be misleading.

const (
	minJobSkills          = 2
	substituteCredit      = 0.5
	coverageShare         = 0.85
	keySkillScale         = 2
	levelGapMin           = 2
	levelGapPenalty       = 10
	yearsShortfallMin     = 3
	yearsShortfallPenalty = 10
)

// Level fit values: the job's title level relative to the resume's seniority.
const (
	LevelMatch = "match" // same level
	LevelAbove = "above" // the job is more senior than the resume
	LevelBelow = "below" // the job is more junior than the resume
)

var levelRank = map[string]int{"Junior": 0, "Mid": 1, "Senior": 2, "Staff+": 3}

// Match is how a resume fits one job.
type Match struct {
	Score         int            // 0–100
	Matched       []string       // job skills the resume has (or implies), most important first
	Missing       []string       // job skills the resume lacks, most important first
	Related       []RelatedSkill // missing job skills credited through a substitute, most important first
	Required      []string       // job skills named in a required section, most important first
	Preferred     []string       // job skills named only as nice-to-have, most important first
	Level         string         // LevelMatch, LevelAbove, LevelBelow, or "" when either level is unknown
	YearsRequired int            // "N+ years" from the job's required sections; 0 when none
}

// RelatedSkill is a missing job skill credited through a substitute on the
// resume: Skill "MySQL" via "PostgreSQL".
type RelatedSkill struct {
	Skill string
	Via   string
}

type jobSkill struct {
	name      string
	weight    float64
	required  bool // named in a required section
	preferred bool // its highest weight comes from a preferred section
}

// jobSkills lists the catalog skills in a job, highest weight first.
func jobSkills(j Job, sections []descSection) []jobSkill {
	key := j.Title + "\n" + strings.Join(j.Tags, ", ")
	best := map[string]*jobSkill{}
	for _, h := range FindSkills(key) {
		best[h.Name] = &jobSkill{name: h.Name, weight: keySkillScale}
	}
	for _, s := range sections {
		w := sectionWeights[s.kind]
		for _, h := range FindSkills(s.text) {
			if w == 0 {
				continue
			}
			js := best[h.Name]
			if js == nil {
				js = &jobSkill{name: h.Name}
				best[h.Name] = js
			}
			if w > js.weight {
				js.weight, js.preferred = w, s.kind == sectionPreferred
			}
			js.required = js.required || s.kind == sectionRequired
		}
	}
	var out []jobSkill
	for _, h := range FindSkills(key + "\n" + j.Description) {
		if js := best[h.Name]; js != nil {
			out = append(out, *js)
		}
	}
	sort.SliceStable(out, func(i, k int) bool { return out[i].weight > out[k].weight })
	return out
}

// MatchJob scores a job against a resume profile. ok is false when the job
// names too few skills to judge.
func MatchJob(j Job, p ResumeProfile) (m Match, ok bool) {
	sections := descriptionSections(j.Description)
	skills := jobSkills(j, sections)
	if len(skills) < minJobSkills {
		return Match{}, false
	}
	m = Match{Matched: []string{}, Missing: []string{}, Related: []RelatedSkill{}, Required: []string{}, Preferred: []string{}}
	own, direct := resumeCredits(p)
	var have, total float64
	for _, s := range skills {
		total += s.weight
		if c, ok := own[s.name]; ok {
			have += s.weight * c
			m.Matched = append(m.Matched, s.name)
		} else {
			m.Missing = append(m.Missing, s.name)
			if via, c := bestSubstitute(s.name, direct); via != "" {
				have += s.weight * substituteCredit * c
				m.Related = append(m.Related, RelatedSkill{Skill: s.name, Via: via})
			}
		}
		if s.required {
			m.Required = append(m.Required, s.name)
		}
		if s.preferred {
			m.Preferred = append(m.Preferred, s.name)
		}
	}
	coverage := have / total
	fit := roleFit(rolesIn(newTextIndex(j.Title), 1), p.Roles, coverage)
	score := int(math.Round(100 * (coverageShare*coverage + (1-coverageShare)*fit)))

	var gap int
	m.Level, gap = levelFit(titleSeniority(j.Title), p.Seniority)
	if gap >= levelGapMin || gap <= -levelGapMin {
		score -= levelGapPenalty
	}
	m.YearsRequired = requiredYears(sections)
	if m.YearsRequired > 0 && p.YearsExperience > 0 && m.YearsRequired-p.YearsExperience >= yearsShortfallMin {
		score -= yearsShortfallPenalty
	}
	if score < 0 {
		score = 0
	}
	m.Score = score
	return m, true
}

// resumeCredits maps each skill the resume covers to its strength credit:
// own lists its skills and the ones they imply, direct only its skills.
func resumeCredits(p ResumeProfile) (own, direct map[string]float64) {
	own, direct = map[string]float64{}, map[string]float64{}
	put := func(m map[string]float64, name string, c float64) {
		if c > m[name] {
			m[name] = c
		}
	}
	for _, s := range p.Skills {
		c := strengthCredit(s.Strength)
		put(own, s.Name, c)
		put(direct, s.Name, c)
		for _, imp := range impliedSkills[s.Name] {
			put(own, imp, c)
		}
	}
	return own, direct
}

// bestSubstitute picks the resume's strongest substitute for a job skill, or
// "" when it has none. Ties go to the earlier one in the group.
func bestSubstitute(name string, direct map[string]float64) (via string, credit float64) {
	for _, o := range substitutesOf(name) {
		if c := direct[o]; c > credit {
			via, credit = o, c
		}
	}
	return via, credit
}

// levelFit compares a job's level with a resume's; gap is job minus resume in
// levels. Either unknown gives "" and 0.
func levelFit(job, resume string) (fit string, gap int) {
	jr, okJ := levelRank[job]
	rr, okR := levelRank[resume]
	if !okJ || !okR {
		return "", 0
	}
	gap = jr - rr
	switch {
	case gap > 0:
		return LevelAbove, gap
	case gap < 0:
		return LevelBelow, gap
	}
	return LevelMatch, 0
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
