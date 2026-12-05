package domain

import (
	"reflect"
	"testing"
)

func TestWordingOfKeepsOnlyRoleSignals(t *testing.T) {
	w := wordingOf("Sam Lee\nSenior Software Engineer, Acme\nBuilt frontend apps. Again: SENIOR SOFTWARE ENGINEER.")
	if !reflect.DeepEqual(w.Families, []string{RoleFrontend}) {
		t.Errorf("families %v", w.Families)
	}
	if !reflect.DeepEqual(w.Titles, []string{"senior software engineer"}) {
		t.Errorf("titles %v (deduplicated, lowercased, stopped at punctuation)", w.Titles)
	}
	if w := wordingOf("Gardening and hiking."); w.Families != nil || len(w.Titles) != 0 {
		t.Errorf("no roles: %+v", w)
	}
}

func TestWordingMetByFamilyWithoutText(t *testing.T) {
	w := RoleWording{Families: []string{RoleBackend}, Titles: []string{}}
	if !wordingMet("Backend Engineer", []string{RoleBackend}, w) || wordingMet("Frontend Engineer", []string{RoleFrontend}, w) {
		t.Error("a family counts only when the resume named it")
	}
}

func TestInterpretResumeSavesWordingForRetargeting(t *testing.T) {
	p := InterpretResume("Backend engineer. Built backend APIs in Go and Python.")
	// A later target is scored from the profile alone, with the same result as at upload.
	r := AnalyzeTarget("Backend Developer", p)
	for _, req := range r.Requirements {
		if req.Kind == ReqWording && !req.Met {
			t.Errorf("wording should be met from the saved profile: %+v", req)
		}
	}
}

func TestWordingLongGenericTitle(t *testing.T) {
	w := wordingOf("Software Development Engineer in Test at Acme")
	if !wordingMet("Software Development Engineer", []string{RoleGeneric}, w) {
		t.Errorf("a three-word title core should be found: %v", w.Titles)
	}
}
