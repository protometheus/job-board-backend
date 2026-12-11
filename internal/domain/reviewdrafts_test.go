package domain

import "testing"

func TestLocateDraftsAnchorsAndDropsBadDrafts(t *testing.T) {
	text := "😀 Led a team. Led a team of five."
	led := "Managed"
	drafts := []Draft{
		{Title: "a", Original: "Led a team", Replacement: &led},
		{Title: "b", Original: "Led a team", Replacement: &led},      // second occurrence
		{Title: "c", Original: "Led a team", Replacement: &led},      // none left
		{Title: "d", Original: "not in the text", Replacement: &led}, // invented
		{Title: "e", Original: "of five", Replacement: nil},          // flag only
		{Title: "f", Original: "team of", Replacement: &led},         // overlaps b and e
	}
	got := LocateDrafts(text, drafts)
	if len(got) != 3 {
		t.Fatalf("want 3 suggestions, got %+v", got)
	}
	if got[0].Start != 3 || got[0].End != 13 || got[1].Start != 15 || got[2].Replacement != nil {
		t.Errorf("offsets (UTF-16, emoji counts 2): %+v", got)
	}
	if got[0].ID == got[1].ID || got[0].Rule != RuleModel {
		t.Errorf("ids must differ per occurrence: %+v", got)
	}
}

func TestLocateDraftsIDsAreStable(t *testing.T) {
	r := "x"
	d := []Draft{{Original: "abc", Replacement: &r}}
	if LocateDrafts("abc", d)[0].ID != LocateDrafts("abc", d)[0].ID {
		t.Error("ids change between runs")
	}
}
