package domain

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Job-title suggestions: a curated catalog of common tech job titles, used to
// autocomplete the inputs where a user types a job title. Each title names a
// role family from roleFamilies (or a generic engineering title), so a picked
// suggestion is one the target fit (targetfit.go) recognizes.

// Suggestion limits.
const (
	DefaultTitleSuggestions = 8
	MaxTitleSuggestions     = 20
	MaxTitleQueryRunes      = 100
)

type titleSeed struct {
	title   string
	family  string // a role family the title names, "" for a generic engineering title
	leveled bool   // gets Senior / Lead / Staff / Junior / Principal variants
}

// titleSeeds lists base titles, most common first.
var titleSeeds = []titleSeed{
	{"Software Engineer", "", true},
	{"Backend Engineer", RoleBackend, true},
	{"Frontend Engineer", RoleFrontend, true},
	{"Full Stack Engineer", RoleFull, true},
	{"Data Engineer", RoleData, true},
	{"DevOps Engineer", RoleDevOps, true},
	{"Machine Learning Engineer", RoleML, true},
	{"Data Scientist", RoleML, true},
	{"Software Developer", "", true},
	{"Backend Developer", RoleBackend, true},
	{"Frontend Developer", RoleFrontend, true},
	{"Full Stack Developer", RoleFull, true},
	{"Site Reliability Engineer", RoleDevOps, true},
	{"Platform Engineer", RoleDevOps, true},
	{"Cloud Engineer", RoleDevOps, true},
	{"Mobile Engineer", RoleMobile, true},
	{"iOS Engineer", RoleMobile, true},
	{"Android Engineer", RoleMobile, true},
	{"Security Engineer", RoleSecurity, true},
	{"QA Engineer", RoleQA, true},
	{"Product Designer", RoleDesign, true},
	{"Engineering Manager", "", false},
	{"Data Analyst", RoleData, true},
	{"AI Engineer", RoleML, true},
	{"ML Engineer", RoleML, true},
	{"Analytics Engineer", RoleData, true},
	{"Infrastructure Engineer", RoleDevOps, true},
	{"Solutions Engineer", "", true},
	{"Solutions Architect", "", true},
	{"Software Architect", "", true},
	{"Web Developer", "", true},
	{"Mobile Developer", RoleMobile, true},
	{"iOS Developer", RoleMobile, true},
	{"Android Developer", RoleMobile, true},
	{"React Developer", "", true},
	{"React Native Developer", "", true},
	{"Java Developer", "", true},
	{"Python Developer", "", true},
	{"Go Developer", "", true},
	{"Node.js Developer", "", true},
	{".NET Developer", "", true},
	{"Ruby on Rails Developer", "", true},
	{"UI Engineer", "", true},
	{"Applied Scientist", RoleML, true},
	{"MLOps Engineer", "", true},
	{"Data Platform Engineer", RoleData, true},
	{"Big Data Engineer", RoleData, true},
	{"Data Architect", "", true},
	{"SRE", RoleDevOps, true},
	{"Systems Engineer", "", true},
	{"Network Engineer", "", true},
	{"Application Security Engineer", RoleSecurity, true},
	{"Cloud Security Engineer", RoleSecurity, true},
	{"Security Analyst", RoleSecurity, true},
	{"Cybersecurity Engineer", RoleSecurity, true},
	{"Cybersecurity Analyst", RoleSecurity, true},
	{"SDET", RoleQA, true},
	{"Test Engineer", RoleQA, true},
	{"QA Analyst", RoleQA, true},
	{"QA Automation Engineer", RoleQA, true},
	{"UX Designer", RoleDesign, true},
	{"UI/UX Designer", RoleDesign, true},
	{"UX Researcher", RoleDesign, false},
	{"Visual Designer", RoleDesign, false},
	{"Interaction Designer", RoleDesign, false},
	{"Embedded Software Engineer", "", true},
	{"Firmware Engineer", "", true},
	{"Game Developer", "", true},
	{"Blockchain Engineer", "", true},
	{"Sales Engineer", "", true},
	{"Support Engineer", "", true},
	{"Forward Deployed Engineer", "", true},
	{"Developer Advocate", "", false},
	{"Senior Engineering Manager", "", false},
	{"Director of Engineering", "", false},
	{"VP of Engineering", "", false},
}

// titleLevels are the level prefixes generated for leveled titles, most common first.
var titleLevels = []string{"Senior", "Lead", "Staff", "Junior", "Principal"}

type catalogTitle struct {
	title, lower string
}

// titleCatalog is every base title, then each level's variants, deduplicated.
var titleCatalog = buildTitleCatalog()

func buildTitleCatalog() []catalogTitle {
	var out []catalogTitle
	seen := map[string]bool{}
	add := func(t string) {
		lower := strings.ToLower(t)
		if !seen[lower] {
			seen[lower] = true
			out = append(out, catalogTitle{t, lower})
		}
	}
	for _, s := range titleSeeds {
		add(s.title)
	}
	for _, level := range titleLevels {
		for _, s := range titleSeeds {
			if s.leveled {
				add(level + " " + s.title)
			}
		}
	}
	return out
}

// SuggestTitles returns up to limit catalog titles matching query, case-insensitively:
// titles starting with it first, then those with it at a word start, then those
// where every query word starts a title word, then any substring match; ties keep
// catalog (popularity) order. An empty query returns the most common titles.
func SuggestTitles(query string, limit int) []string {
	limit = max(1, min(limit, MaxTitleSuggestions))
	q := strings.ToLower(strings.Join(strings.Fields(query), " "))
	if utf8.RuneCountInString(q) > MaxTitleQueryRunes {
		q = string([]rune(q)[:MaxTitleQueryRunes])
	}
	type hit struct{ tier, index int }
	var hits []hit
	for i, t := range titleCatalog {
		if tier, ok := titleMatchTier(t.lower, q); ok {
			hits = append(hits, hit{tier, i})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].tier < hits[b].tier })
	out := make([]string, 0, min(limit, len(hits)))
	for _, h := range hits[:min(limit, len(hits))] {
		out = append(out, titleCatalog[h.index].title)
	}
	return out
}

func titleMatchTier(title, q string) (int, bool) {
	switch {
	case strings.HasPrefix(title, q):
		return 0, true
	case atWordStart(title, q):
		return 1, true
	case allWordPrefixes(title, q):
		return 2, true
	case strings.Contains(title, q):
		return 3, true
	}
	return 0, false
}

// atWordStart reports whether q occurs in s right after a non-alphanumeric rune.
func atWordStart(s, q string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], q)
		if i < 0 {
			return false
		}
		i += from
		prev, _ := utf8.DecodeLastRuneInString(s[:i])
		if i == 0 || !(unicode.IsLetter(prev) || unicode.IsDigit(prev)) {
			return true
		}
		from = i + 1
	}
}

// allWordPrefixes reports whether every word of q starts some word of title.
func allWordPrefixes(title, q string) bool {
	words := strings.FieldsFunc(title, func(r rune) bool { return !(unicode.IsLetter(r) || unicode.IsDigit(r)) })
	for _, qw := range strings.Fields(q) {
		found := false
		for _, w := range words {
			if strings.HasPrefix(w, qw) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
