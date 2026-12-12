package domain

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// slice16 cuts text by UTF-16 code units, the way a JavaScript string does.
func slice16(text string, start, end int) string {
	return string(utf16.Decode(utf16.Encode([]rune(text))[start:end]))
}

func byRule(s []Suggestion, rule string) []Suggestion {
	var out []Suggestion
	for _, x := range s {
		if x.Rule == rule {
			out = append(out, x)
		}
	}
	return out
}

func TestReviewRules(t *testing.T) {
	tests := []struct {
		name, text, rule string
		originals        []string
		replacements     []string // "<nil>" for a flag
	}{
		{"weak opener", "• Responsible for the billing API\n- helped the team ship\n* Worked on search\nAssisted with audits",
			RuleWeakOpener, []string{"Responsible for", "helped", "Worked on", "Assisted with"}, []string{"Led", "Supported", "Built", "Supported"}},
		{"weak opener only leads a line", "Our team helped customers", RuleWeakOpener, nil, nil},
		{"wordy", "Utilized Go in order to cut latency; utilizing Redis", RuleWordy,
			[]string{"Utilized", "in order to", "utilizing"}, []string{"Used", "to", "using"}},
		{"first person", "• I built the API\n- My team shipped it\nI", RuleFirstPerson, []string{"I ", "My "}, []string{"", ""}},
		{"filler", "Led various teams and successfully shipped it", RuleFiller,
			[]string{"various ", "successfully "}, []string{"", ""}},
		{"spacing", "Built  the API\n  indented line\ntrailing  \nend", RuleSpacing, []string{"  "}, []string{" "}},
		{"spacing kept when a line has several runs", "Built  the   API\nAcme  Inc  2020\nShipped  it", RuleSpacing, []string{"  "}, []string{" "}},
		{"no numbers", "• Built the billing API for the team\n• Cut costs 30% with caching in the API\n• Led it\n• Wrote docs for every new service",
			RuleNoNumbers, []string{"Built the billing API for the team", "Wrote docs for every new service"}, []string{"<nil>", "<nil>"}},
		{"dates to the common style", "Acme  Jan 2020 - Mar 2021\nBeta  Apr 2021 - Present\nGamma  06/2019 - 12/2019", RuleDateFormat,
			[]string{"06/2019", "12/2019"}, []string{"Jun 2019", "Dec 2019"}},
		{"dates to slashes", "A 01/2020 - 03/2021\nB 04/2021 - 05/2022\nC Jun 2019 - Dec 2019", RuleDateFormat,
			[]string{"Jun 2019", "Dec 2019"}, []string{"06/2019", "12/2019"}},
		{"dates already consistent", "A Jan 2020 - Mar 2021\nB 2018 - 2019", RuleDateFormat, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := byRule(ReviewResume(tc.text, ""), tc.rule)
			if len(got) != len(tc.originals) {
				t.Fatalf("got %d suggestions %+v, want %d", len(got), got, len(tc.originals))
			}
			for i, s := range got {
				want := tc.replacements[i]
				switch {
				case s.Original != tc.originals[i]:
					t.Errorf("#%d original %q, want %q", i, s.Original, tc.originals[i])
				case want == "<nil>" && s.Replacement != nil:
					t.Errorf("#%d should only flag, got replacement %q", i, *s.Replacement)
				case want != "<nil>" && (s.Replacement == nil || *s.Replacement != want):
					t.Errorf("#%d replacement %v, want %q", i, s.Replacement, want)
				}
				if s.ID == "" || s.Title == "" || s.Detail == "" {
					t.Errorf("#%d has empty fields: %+v", i, s)
				}
			}
		})
	}
}

func TestReviewOffsetsAreUTF16(t *testing.T) {
	// "é" is 2 UTF-8 bytes but 1 unit; the emoji is 4 bytes and 2 units.
	text := "Café 😀 résumé\n• Utilized Go  for 😀 café work"
	got := ReviewResume(text, "")
	if len(byRule(got, RuleWordy)) != 1 || len(byRule(got, RuleSpacing)) != 1 {
		t.Fatalf("unexpected suggestions: %+v", got)
	}
	for _, s := range got {
		if slice16(text, s.Start, s.End) != s.Original {
			t.Errorf("%s: units [%d,%d) = %q, original %q", s.Rule, s.Start, s.End, slice16(text, s.Start, s.End), s.Original)
		}
	}
	if w := byRule(got, RuleWordy)[0]; w.Start != 17 {
		t.Errorf("wordy start = %d, want 17 UTF-16 units", w.Start)
	}
}

func TestReviewIDsAreStable(t *testing.T) {
	text := "• Utilized Go\n• Utilized Go\n• Built it  now"
	a, b := ReviewResume(text, ""), ReviewResume(text, "")
	if len(a) != len(b) || len(a) < 3 {
		t.Fatalf("got %d and %d suggestions", len(a), len(b))
	}
	ids := map[string]bool{}
	for i := range a {
		if a[i].ID != b[i].ID {
			t.Errorf("id changed across rescans: %s vs %s", a[i].ID, b[i].ID)
		}
		ids[a[i].ID] = true
	}
	if len(ids) != len(a) {
		t.Errorf("identical findings must still get distinct ids: %+v", a)
	}
	// Edits elsewhere don't change the id of an untouched suggestion.
	c := ReviewResume("Summary text\n"+text, "")
	if got := byRule(c, RuleSpacing); got[0].ID != byRule(a, RuleSpacing)[0].ID {
		t.Errorf("spacing id changed after unrelated edit")
	}
}

func TestReviewTargetSkill(t *testing.T) {
	text := "Sam Lee\nSkills: Python, SQL\nExperience\n• Built reports\n  • Wrote tests\nEducation\n• BSc"
	if got := byRule(ReviewResume(text, ""), RuleTargetSkill); len(got) != 0 {
		t.Errorf("no target role, no skill suggestions; got %+v", got)
	}
	got := byRule(ReviewResume(text, "Senior React Developer"), RuleTargetSkill)
	if len(got) == 0 {
		t.Fatal("expected a missing-skill suggestion for React")
	}
	s := got[0]
	if s.Original != "  • Wrote tests" {
		t.Errorf("should anchor on the last Experience bullet, got %q", s.Original)
	}
	if s.Replacement == nil || !strings.HasPrefix(*s.Replacement, "  • Wrote tests\n  • ") || !strings.Contains(*s.Replacement, "React") {
		t.Errorf("replacement should add an indented React bullet after the line: %+v", s.Replacement)
	}
	if !strings.Contains(s.Title, "React") {
		t.Errorf("title %q should name React", s.Title)
	}
}

func TestReviewTargetSkillWithoutBullets(t *testing.T) {
	text := "Sam Lee\nSkills: Python, SQL\nBuilt reports"
	got := byRule(ReviewResume(text, "Senior React Developer"), RuleTargetSkill)
	if len(got) == 0 {
		t.Fatal("expected a missing-skill flag for React")
	}
	for _, s := range got {
		if s.Replacement != nil || s.Original != "Skills: Python, SQL" || !strings.Contains(s.Detail, "[") {
			t.Errorf("without bullets, flag the Skills line and give the example in the detail: %+v", s)
		}
	}
}

func TestReviewScore(t *testing.T) {
	if ReviewScore("", nil) != 100 {
		t.Error("a resume with no suggestions scores 100")
	}
	text := strings.Repeat("word ", 100)
	s := []Suggestion{{Replacement: replaceWith("")}, {}}
	if got := ReviewScore(text, s); got != 95 {
		t.Errorf("score = %d, want 95", got)
	}
	if got := ReviewScore("x", make([]Suggestion, 200)); got != 0 {
		t.Errorf("score floors at 0, got %d", got)
	}
}
