package domain

import (
	"strings"
	"testing"
)

func TestHasDescription(t *testing.T) {
	for desc, want := range map[string]bool{
		"":            false,
		"   ":         false,
		"See website": false,
		strings.Repeat("a", MinDescriptionChars-1):            false,
		"  " + strings.Repeat("é", MinDescriptionChars) + " ": true, // counts characters, not bytes
		strings.Repeat("Build APIs in Go. ", 10):              true,
	} {
		if got := HasDescription(Job{Description: desc}); got != want {
			t.Errorf("HasDescription(%q) = %v, want %v", desc, got, want)
		}
	}
}
