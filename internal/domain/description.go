package domain

import (
	"strings"
	"unicode/utf8"
)

// MinDescriptionChars is the shortest description that counts as real.
// Anything shorter is a placeholder ("TBD", "See website") or missing.
const MinDescriptionChars = 80

// HasDescription reports whether a job has a real description. Jobs without
// one are excluded from results.
func HasDescription(j Job) bool {
	return utf8.RuneCountInString(strings.TrimSpace(j.Description)) >= MinDescriptionChars
}
