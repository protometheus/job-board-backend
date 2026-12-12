package domain

import (
	"strings"
	"testing"
)

func TestExampleBullet(t *testing.T) {
	if got := ExampleBullet("git"); !strings.HasPrefix(got, "Used Git") {
		t.Errorf("Git has its own example, got %q", got)
	}
	if got := ExampleBullet("Jest"); !strings.Contains(got, "Jest") || !strings.Contains(got, "tests") {
		t.Errorf("Jest uses the testing example, got %q", got)
	}
	if got := ExampleBullet("Unknownish"); !strings.Contains(got, "Unknownish") || strings.Contains(got, "%s") {
		t.Errorf("unknown skills get the generic example, got %q", got)
	}
}

func TestExamplesAvoidWordyTerms(t *testing.T) {
	all := []string{genericExample}
	for _, ex := range skillExamples {
		all = append(all, ex)
	}
	for _, ex := range categoryExamples {
		all = append(all, ex)
	}
	for _, ex := range all {
		if len(wordyFindings(ex)) != 0 || len(weakOpenerFindings(ex)) != 0 {
			t.Errorf("example %q would trip the review's own rules", ex)
		}
	}
}
