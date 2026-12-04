package domain

import (
	"regexp"
	"sort"
	"strings"
)

// Keyword relevance.
//
//   - Whole-word matching with common suffixes: "engineer" matches "engineers"
//     and "engineering", but "java" doesn't match "javascript".
//   - Synonyms: "software engineer" also matches "Software Developer".
//   - Seniority words ("senior", "staff", …) are a bonus, not a requirement.
//   - Filler words ("remote", "jobs", …) are ignored.
//
// A job matches when every required term is in its title, or every required
// term appears somewhere and at least one is in the title. A single term may
// match outside the title only through a tag or two or more mentions.

var stopWords = setOf("and", "or", "the", "a", "an", "of", "in", "for", "to", "with", "at", "remote", "job", "jobs",
	"position", "positions", "role", "roles", "opening", "openings", "hiring", "us", "usa", "work", "from", "home")

var seniority = setOf("senior", "sr", "junior", "jr", "staff", "principal", "lead", "mid", "entry", "level",
	"ii", "iii", "iv", "intern", "associate", "head", "chief")

// Each group's members are interchangeable in queries and titles.
var synonymGroups = [][]string{
	{"engineer", "developer", "programmer", "swe", "coder"},
	{"frontend", "front-end", "front end"},
	{"backend", "back-end", "back end"},
	{"fullstack", "full-stack", "full stack"},
	{"devops", "sre", "site reliability", "platform engineer"},
	{"ml", "machine learning"},
	{"ai", "artificial intelligence"},
	{"js", "javascript"},
	{"ts", "typescript"},
	{"go", "golang"},
	{"k8s", "kubernetes"},
	{"ux", "user experience"},
	{"ui", "user interface"},
	{"qa", "quality assurance", "test automation", "sdet"},
	{"security", "cybersecurity", "infosec", "appsec"},
	{"data scientist", "data science"},
	{"pm", "product manager"},
	{"ios", "swift"},
}

var (
	synonyms       = map[string][]string{}
	synonymPhrases []string // multi-word synonym keys, longest first
	separators     = regexp.MustCompile(`[- ]`)
	leadingJunk    = regexp.MustCompile(`^[^a-z0-9+#.]+`)
	trailingJunk   = regexp.MustCompile(`[^a-z0-9+#]+$`)
)

func init() {
	for _, group := range synonymGroups {
		for _, word := range group {
			synonyms[word] = group
			if strings.Contains(word, " ") {
				synonymPhrases = append(synonymPhrases, word)
			}
		}
	}
	sort.SliceStable(synonymPhrases, func(i, k int) bool { return len(synonymPhrases[i]) > len(synonymPhrases[k]) })
}

func setOf(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// term is one query word (with its synonyms), matched as a whole word.
type term struct{ re *regexp.Regexp }

func newTerm(word string) term {
	group := synonyms[word]
	if group == nil {
		group = []string{word}
	}
	alts := make([]string, len(group))
	for i, w := range group {
		alts[i] = separators.ReplaceAllString(regexp.QuoteMeta(w), "[- ]?")
	}
	// Longest suffix first; whole-word boundaries are checked by containsBounded.
	return term{re: regexp.MustCompile(`(?i)(?:` + strings.Join(alts, "|") + `)(?:ers|ing|es|ed|er|s)?`)}
}

func (t term) in(s string) bool { return containsBounded(t.re, s, isASCIIAlnum) }

func (t term) count(s string) int { return countBounded(t.re, s, isASCIIAlnum) }

// Query is a parsed keyword search.
type Query struct {
	required []term
	soft     []term
	phrase   string
}

// Tokenize splits keywords into multi-word synonym phrases ("machine learning") first, then words.
func Tokenize(keywords string) []string {
	text := " " + strings.Join(strings.Fields(strings.ToLower(keywords)), " ") + " "
	var tokens []string
	for _, phrase := range synonymPhrases {
		if strings.Contains(text, " "+phrase+" ") {
			tokens = append(tokens, phrase)
			text = strings.Replace(text, " "+phrase+" ", " ", 1)
		}
	}
	for _, w := range strings.Split(text, " ") {
		w = trailingJunk.ReplaceAllString(leadingJunk.ReplaceAllString(w, ""), "")
		if w != "" {
			tokens = append(tokens, w)
		}
	}
	return tokens
}

// BuildQuery parses keywords into required terms, seniority (bonus) terms and the phrase.
func BuildQuery(keywords string) Query {
	q := Query{phrase: strings.Join(strings.Fields(strings.ToLower(keywords)), " ")}
	for _, tok := range Tokenize(keywords) {
		switch {
		case stopWords[tok]:
		case seniority[tok]:
			q.soft = append(q.soft, newTerm(tok))
		default:
			q.required = append(q.required, newTerm(tok))
		}
	}
	return q
}

// Relevance scores a job for a query; 0 means "not a match".
//
//	+4 every required term in the title, +2 some in the title, +1 all anywhere,
//	+3 the exact query phrase in the title, +1 per matched seniority word, +1 base.
func Relevance(j Job, q Query) int {
	if len(q.required) == 0 && len(q.soft) == 0 {
		return 1
	}
	inTitle, allAnywhere := 0, true
	for _, t := range q.required {
		titleHit := t.in(j.Title)
		if titleHit {
			inTitle++
		}
		if !titleHit && !t.in(j.SearchText) {
			allAnywhere = false
		}
	}
	allInTitle := inTitle == len(q.required)
	matches := len(q.required) == 0 || allInTitle || (allAnywhere && inTitle > 0) ||
		(len(q.required) == 1 && allAnywhere && strongOutsideTitle(j, q.required[0]))
	if !matches {
		return 0
	}

	score := 1
	if allInTitle {
		score += 4
	}
	if inTitle > 0 {
		score += 2
	}
	if allAnywhere {
		score++
	}
	if q.phrase != "" && strings.Contains(strings.ToLower(j.Title), q.phrase) {
		score += 3
	}
	for _, t := range q.soft {
		if t.in(j.Title) {
			score++
		}
	}
	return score
}

// strongOutsideTitle: for a single-term match outside the title, a tag or at least two mentions.
func strongOutsideTitle(j Job, t term) bool {
	for _, tag := range j.Tags {
		if t.in(tag) {
			return true
		}
	}
	return t.count(j.SearchText) >= 2
}
