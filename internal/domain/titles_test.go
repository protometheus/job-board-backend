package domain

import (
	"slices"
	"strings"
	"testing"
)

func TestTitleCatalogLinesUpWithTargetFit(t *testing.T) {
	for _, s := range titleSeeds {
		r := AnalyzeTarget(s.title, ResumeProfile{})
		if !r.Recognized {
			t.Errorf("%q is not recognized by the target fit", s.title)
		}
		if s.family != "" && !slices.Contains(r.Roles, s.family) {
			t.Errorf("%q: roles %v, want %s", s.title, r.Roles, s.family)
		}
		if _, ok := roleProfiles[s.family]; s.family != "" && !ok {
			t.Errorf("%q: no role profile for %s", s.title, s.family)
		}
	}
	families := map[string]bool{}
	for _, s := range titleSeeds {
		families[s.family] = true
	}
	for _, f := range roleFamilies {
		if !families[f.name] {
			t.Errorf("no title for role family %s", f.name)
		}
	}
}

func TestTitleCatalogLevelsAndDedup(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range titleCatalog {
		if seen[c.lower] {
			t.Fatalf("duplicate %q", c.title)
		}
		seen[c.lower] = true
	}
	for _, want := range []string{"senior backend engineer", "staff data engineer", "junior frontend developer", "principal software engineer", "lead devops engineer"} {
		if !seen[want] {
			t.Errorf("missing generated %q", want)
		}
	}
	if seen["staff engineering manager"] || seen["lead engineering manager"] || seen["junior engineering manager"] {
		t.Error("engineering manager should not get IC level variants")
	}
}

func TestSuggestTitlesRanking(t *testing.T) {
	got := SuggestTitles("back", 8)
	if len(got) != 8 || got[0] != "Backend Engineer" || got[1] != "Backend Developer" || got[2] != "Senior Backend Engineer" {
		t.Fatalf("back: %v", got)
	}
	for _, g := range got {
		if !strings.Contains(strings.ToLower(g), "back") {
			t.Errorf("back: unrelated %q", g)
		}
	}
	// Case-insensitive, whitespace-tolerant; word-start beats substring.
	if got := SuggestTitles("  DATA   eng ", 3); len(got) != 3 || got[0] != "Data Engineer" {
		t.Fatalf("data eng: %v", got)
	}
	// Every query word may start a different title word.
	if got := SuggestTitles("sen back", 2); len(got) == 0 || got[0] != "Senior Backend Engineer" {
		t.Fatalf("sen back: %v", got)
	}
	// Word start ranks above a mid-word substring, even one earlier in the catalog.
	got = SuggestTitles("ai", 20)
	if got[0] != "AI Engineer" || got[1] != "Senior AI Engineer" || slices.Index(got, "Blockchain Engineer") < slices.Index(got, "Principal AI Engineer") {
		t.Fatalf("ai: %v", got)
	}
	if got := SuggestTitles("net", 2); got[0] != "Network Engineer" || got[1] != ".NET Developer" {
		t.Fatalf("net: %v", got)
	}
}

func TestSuggestTitlesEdgeCases(t *testing.T) {
	if got := SuggestTitles("", 5); len(got) != 5 || got[0] != "Software Engineer" {
		t.Fatalf("empty: %v", got)
	}
	if got := SuggestTitles("", 500); len(got) != MaxTitleSuggestions {
		t.Fatalf("limit cap: %d", len(got))
	}
	if got := SuggestTitles("zzzz", 8); len(got) != 0 {
		t.Fatalf("no match: %v", got)
	}
	if got := SuggestTitles(".net", 1); len(got) != 1 || got[0] != ".NET Developer" {
		t.Fatalf(".net: %v", got)
	}
	if got := SuggestTitles(strings.Repeat("a", 500), 8); len(got) != 0 {
		t.Fatalf("long: %v", got)
	}
}
