package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Rule ids of the resume review, in the order the rules run.
const (
	RuleWeakOpener  = "weak-opener"
	RuleWordy       = "wordy"
	RuleFirstPerson = "first-person"
	RuleFiller      = "filler"
	RuleDateFormat  = "date-format"
	RuleSpacing     = "spacing"
	RuleNoNumbers   = "no-numbers"
	RuleTargetSkill = "target-skill"
)

// Suggestion is one span of a resume text worth changing. Start and End count
// UTF-16 code units (the unit of JavaScript strings and the Docs API), so the
// caller can slice its own text without converting. A nil Replacement only
// flags the span; an empty one deletes it.
type Suggestion struct {
	ID          string
	Rule        string
	Title       string
	Detail      string
	Start, End  int
	Original    string
	Replacement *string
}

// finding is a suggestion located by byte offsets in the text.
type finding struct {
	rule, title, detail string
	start, end          int // byte offsets
	replacement         *string
}

func replaceWith(s string) *string { return &s }

// ReviewResume finds the span-level improvements in a resume's text, ordered by
// position. A non-empty target adds a flag for each skill that role needs and
// the text lacks. IDs stay the same when the same text is reviewed again:
// each is a hash of the rule, the original, the replacement and how many
// identical suggestions come before it.
func ReviewResume(text, target string) []Suggestion {
	var found []finding
	for _, rule := range reviewRules {
		found = append(found, rule(text)...)
	}
	if t := strings.TrimSpace(target); t != "" {
		found = append(found, targetSkillFindings(text, t)...)
	}
	return buildSuggestions(text, found)
}

// buildSuggestions orders findings by position and gives each its UTF-16
// offsets and stable id.
func buildSuggestions(text string, found []finding) []Suggestion {
	sort.SliceStable(found, func(i, k int) bool {
		if found[i].start != found[k].start {
			return found[i].start < found[k].start
		}
		return found[i].end < found[k].end
	})
	units := utf16Offsets(text)
	seen := map[string]int{}
	out := make([]Suggestion, 0, len(found))
	for _, f := range found {
		orig := text[f.start:f.end]
		key := f.rule + "\x00" + orig + "\x00" + replacementKey(f.replacement)
		seen[key]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d", key, seen[key])))
		out = append(out, Suggestion{ID: hex.EncodeToString(sum[:6]), Rule: f.rule, Title: f.title,
			Detail: f.detail, Start: units[f.start], End: units[f.end], Original: orig, Replacement: f.replacement})
	}
	return out
}

func replacementKey(r *string) string {
	if r == nil {
		return "flag"
	}
	return "set:" + *r
}

// ReviewScore rates a resume 0–100 from its suggestions: each fix costs 2 points
// and each flag 3, per 100 words (a resume counts as at least 100 words), so
// long resumes aren't punished for length alone.
func ReviewScore(text string, s []Suggestion) int {
	weighted := 0
	for _, x := range s {
		weighted += 2
		if x.Replacement == nil {
			weighted++
		}
	}
	words := max(len(strings.Fields(text)), 100)
	return max(0, 100-weighted*100/words)
}

// utf16Offsets maps every byte offset in text (including len(text)) to the
// UTF-16 code units before it.
func utf16Offsets(text string) []int {
	units := make([]int, len(text)+1)
	n := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		for k := 0; k < size; k++ {
			units[i+k] = n
		}
		n++
		if r >= 0x10000 {
			n++
		}
		i += size
	}
	units[len(text)] = n
	return units
}
