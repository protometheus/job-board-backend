package domain

import "strings"

// RuleModel is the rule id of a suggestion written by a language model.
const RuleModel = "model"

// Draft is a suggestion without a position, such as a model writes it: the
// text it quotes, what should replace it (nil flags the spot only) and why.
type Draft struct {
	Title, Detail, Original string
	Replacement             *string
}

// LocateDrafts anchors drafts in text. A draft whose Original isn't in the
// text verbatim, or whose span overlaps an earlier draft's, is dropped, so a
// model can't point at text that isn't there. Each draft takes the first
// free occurrence of its Original.
func LocateDrafts(text string, drafts []Draft) []Suggestion {
	var found []finding
	for _, d := range drafts {
		if d.Original == "" || (d.Replacement != nil && *d.Replacement == d.Original) {
			continue
		}
		if start, ok := freeOccurrence(text, d.Original, found); ok {
			found = append(found, finding{rule: RuleModel, title: d.Title, detail: d.Detail,
				start: start, end: start + len(d.Original), replacement: d.Replacement})
		}
	}
	return buildSuggestions(text, found)
}

func freeOccurrence(text, sub string, taken []finding) (int, bool) {
	for from := 0; from < len(text); {
		i := strings.Index(text[from:], sub)
		if i < 0 {
			return 0, false
		}
		start := from + i
		if !overlaps(taken, start, start+len(sub)) {
			return start, true
		}
		from = start + 1
	}
	return 0, false
}

func overlaps(taken []finding, start, end int) bool {
	for _, f := range taken {
		if start < f.end && f.start < end {
			return true
		}
	}
	return false
}
