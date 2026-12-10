package domain

import (
	"sort"
	"strings"
)

// Finding skills in text: plain substring search over an ASCII-lowercased copy
// (same byte offsets as the original), with whole-word checks on both sides.
// Aliases written "=Word" are searched case-sensitively in the original text.

type alias struct {
	text    string
	exact   bool                   // match case-sensitively
	context func(rest string) bool // optional check on the text after a match
}

type skillEntry struct {
	name, category string
	aliases        []alias
}

var skillEntries = buildSkillEntries()

func buildSkillEntries() []skillEntry {
	out := make([]skillEntry, len(skillCatalog))
	for i, def := range skillCatalog {
		e := skillEntry{name: def.name, category: def.category}
		for _, a := range def.aliases {
			switch {
			case a == goAliasExact:
				e.aliases = append(e.aliases, alias{text: a[1:], exact: true, context: goContext})
			case strings.HasPrefix(a, "="):
				e.aliases = append(e.aliases, alias{text: a[1:], exact: true})
			default:
				e.aliases = append(e.aliases, alias{text: a})
			}
		}
		out[i] = e
	}
	return out
}

// asciiLower lowercases A–Z only, so byte offsets match the original string.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// textIndex holds a text in both cases for repeated skill searches.
type textIndex struct{ orig, lower string }

func newTextIndex(s string) textIndex { return textIndex{orig: s, lower: asciiLower(s)} }

// count returns how many whole-word matches of a the text holds.
func (t textIndex) count(a alias) int {
	hay, needle := t.lower, a.text
	if a.exact {
		hay = t.orig
	} else {
		needle = asciiLower(needle)
	}
	n := 0
	for off := 0; off < len(hay); {
		i := strings.Index(hay[off:], needle)
		if i < 0 {
			break
		}
		start, end := off+i, off+i+len(needle)
		if boundedAt(hay, start, end) && (a.context == nil || a.context(t.orig[end:])) {
			n++
		}
		off = start + 1
	}
	return n
}

// boundedAt reports whether hay[start:end] isn't part of a longer word. A
// match that starts or ends with punctuation (".net", "c++") only needs the
// letter side checked.
func boundedAt(hay string, start, end int) bool {
	if start > 0 && isASCIIAlnum(hay[start]) && isASCIIAlnum(hay[start-1]) {
		return false
	}
	if end < len(hay) && isASCIIAlnum(hay[end-1]) && isASCIIAlnum(hay[end]) {
		return false
	}
	return true
}

// goContext decides whether "Go" names the language, from the text after it:
// a list separator, a capitalized word that isn't a phrasal verb ("Go To
// Market"), or a programming noun.
func goContext(rest string) bool {
	if rest == "" {
		return true
	}
	switch rest[0] {
	case ',', ';', '/', ')', '|', ':', '\n':
		return true
	case ' ', '\t':
	default:
		return false
	}
	word := strings.TrimLeft(rest, " \t")
	if end := strings.IndexFunc(word, func(r rune) bool { return r > 127 || !isASCIIAlnum(byte(r)) }); end >= 0 {
		word = word[:end]
	}
	if word == "" {
		return true
	}
	lw := asciiLower(word)
	if goPhrasal[lw] {
		return false
	}
	return (word[0] >= 'A' && word[0] <= 'Z') || goNouns[lw]
}

var (
	goPhrasal = setOf("to", "live", "ahead", "beyond", "getting", "further", "back", "out", "above", "the", "a", "an")
	goNouns   = setOf("developer", "developers", "engineer", "engineers", "programming", "services", "service",
		"microservices", "backend", "code", "language", "modules", "routines", "and", "or")
)

// SkillHit is one skill found in a text, with how often it appeared and, in a
// resume, how firmly.
type SkillHit struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Mentions int    `json:"mentions"`
	// Additive, resumes only: StrengthStrong, StrengthNormal or StrengthWeak
	// (see skillstrength.go); empty for job skills and older profiles.
	Strength string `json:"strength,omitempty"`
}

// FindSkills lists the catalog skills in text, most-mentioned first.
func FindSkills(text string) []SkillHit {
	t := newTextIndex(text)
	var hits []SkillHit
	for _, e := range skillEntries {
		n := 0
		for _, a := range e.aliases {
			n += t.count(a)
		}
		if n > 0 {
			hits = append(hits, SkillHit{Name: e.name, Category: e.category, Mentions: n})
		}
	}
	sort.SliceStable(hits, func(i, k int) bool {
		if hits[i].Mentions != hits[k].Mentions {
			return hits[i].Mentions > hits[k].Mentions
		}
		return hits[i].Name < hits[k].Name
	})
	return hits
}
