package domain

import (
	"regexp"
	"strconv"
	"strings"
)

// Job description sections policy: where a posting names a skill says how much
// it matters, so the match weighs each skill by the section it appears in.
//
//   - A heading is a short line (at most headingMaxWords words, not a bullet)
//     that starts with a known phrase, or ends with one when it ends in ":" or
//     has at most suffixMaxWords words ("Minimum Qualifications", "Perks &
//     Benefits", but not "Experience with Rust is a bonus"), or any short
//     line ending in ":".
//     Phrases are checked preferred first, then skip, then required, so
//     "Preferred Qualifications" is preferred, not required.
//   - Required ("Requirements", "Qualifications", "What you'll need", "Must
//     have"): weight requiredWeight.
//   - Preferred ("Nice to have", "Bonus", "Preferred", "Pluses"): weight
//     preferredWeight.
//   - Skip ("About us", "Benefits", "Perks", "Our stack", equal-opportunity
//     boilerplate): weight 0, so the skill isn't part of the job at all.
//     A line mentioning "equal opportunity" starts a skip section at any length.
//   - Text before the first heading, and under any other heading ending in
//     ":" ("Responsibilities:"), is unlabeled: weight plainWeight, as before.
//   - Title and tags still weigh keySkillScale, the most. A skill named in
//     several places takes its highest weight.
//
// A description with no recognized heading is all unlabeled, so it scores
// exactly as it did before sections existed.

const (
	requiredWeight  = 1.5
	plainWeight     = 1.0
	preferredWeight = 0.5
	headingMaxWords = 6
	suffixMaxWords  = 3
)

type sectionKind int

const (
	sectionPlain sectionKind = iota
	sectionRequired
	sectionPreferred
	sectionSkip
)

var sectionWeights = map[sectionKind]float64{
	sectionPlain: plainWeight, sectionRequired: requiredWeight, sectionPreferred: preferredWeight, sectionSkip: 0,
}

// Heading phrases, lowercase, in the order they are checked.
var sectionPhrases = []struct {
	kind    sectionKind
	phrases []string
}{
	{sectionPreferred, []string{"nice to have", "nice-to-have", "nice to haves", "nice-to-haves", "bonus", "bonus points",
		"preferred", "preferred qualifications", "preferred skills", "pluses"}},
	{sectionSkip, []string{"about us", "about the company", "who we are", "benefits", "perks", "what we offer",
		"our stack", "our tech stack", "equal opportunity", "eeo"}},
	{sectionRequired, []string{"requirements", "required skills", "required qualifications", "qualifications",
		"what you'll need", "what you need", "what you will need", "must have", "must-have", "must haves", "must-haves"}},
}

type descSection struct {
	kind sectionKind
	text string
}

// descriptionSections splits a job description at its headings. Text before
// the first heading is one unlabeled section.
func descriptionSections(desc string) []descSection {
	out := []descSection{{kind: sectionPlain}}
	for _, line := range strings.Split(desc, "\n") {
		if k, ok := headingKind(line); ok {
			out = append(out, descSection{kind: k})
		}
		cur := &out[len(out)-1]
		cur.text += line + "\n"
	}
	return out
}

// headingKind reports whether a line is a section heading, and which kind.
func headingKind(line string) (sectionKind, bool) {
	t := strings.TrimSpace(line)
	low := asciiLower(strings.ReplaceAll(t, "’", "'"))
	if strings.Contains(low, "equal opportunity") || strings.Contains(low, "equal employment opportunity") {
		return sectionSkip, true
	}
	if strings.HasPrefix(t, "•") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
		return 0, false
	}
	colon := strings.HasSuffix(strings.TrimRight(low, " *"), ":")
	h := strings.Trim(low, " #*:-–")
	words := strings.Fields(h)
	if h == "" || len(words) > headingMaxWords {
		return 0, false
	}
	for _, g := range sectionPhrases {
		for _, p := range g.phrases {
			if h == p || strings.HasPrefix(h, p+" ") || (strings.HasSuffix(h, " "+p) && (colon || len(words) <= suffixMaxWords)) {
				return g.kind, true
			}
		}
	}
	return sectionPlain, colon
}

// yearsWanted matches "5+ years", "3-5 years", "3 to 5 yrs"; the first number is the minimum.
var yearsWanted = regexp.MustCompile(`(?i)\b(\d{1,2})\s*\+?\s*(?:(?:-|–|to)\s*\d{1,2}\s*\+?\s*)?(?:years?|yrs?)\b`)

// requiredYears is the largest "N+ years" minimum in the job's required
// sections, or 0 when they state none.
func requiredYears(sections []descSection) int {
	years := 0
	for _, s := range sections {
		if s.kind != sectionRequired {
			continue
		}
		for _, m := range yearsWanted.FindAllStringSubmatch(s.text, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n <= 20 && n > years {
				years = n
			}
		}
	}
	return years
}
