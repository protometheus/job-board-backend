package domain

import (
	"regexp"
	"strings"
)

// RoleWording is how a resume names roles, kept with the interpretation so a
// new target title can be scored without the resume text: the role families
// it names at least once, and short job-title phrases around generic words
// ("senior software engineer"). It holds no other text.
type RoleWording struct {
	Families []string `json:"families"`
	Titles   []string `json:"titles"`
}

// titlePhrase is a generic title word with up to four words before it, not
// across punctuation ("Node.js" is one word; "apps. Then" ends a phrase).
var titlePhrase = regexp.MustCompile(`(?i)(?:[\p{L}\d+#-]+(?:\.[\p{L}\d]+)*[ \t]+){0,4}(?:engineer|engineering|developer|programmer|architect|swe|coder)\b`)

const maxTitlePhrases = 30

func wordingOf(text string) RoleWording {
	w := RoleWording{Families: rolesIn(newTextIndex(text), 1), Titles: []string{}}
	seen := map[string]bool{}
	for _, m := range titlePhrase.FindAllString(text, -1) {
		p := strings.ToLower(strings.Join(strings.Fields(m), " "))
		if !seen[p] && len(w.Titles) < maxTitlePhrases {
			seen[p] = true
			w.Titles = append(w.Titles, p)
		}
	}
	return w
}

// wordingMet reports whether the resume names the role the way postings do:
// a family's phrase ("frontend"), or for a general title the title itself
// without level words ("Software Engineer"), since words like "engineer"
// appear in nearly every resume.
func wordingMet(title string, roles []string, w RoleWording) bool {
	for _, role := range roles {
		if role == RoleGeneric {
			core := strings.ToLower(strings.Join(strings.Fields(levelWords.ReplaceAllString(title, " ")), " "))
			for _, t := range w.Titles {
				if core != "" && strings.Contains(t, core) {
					return true
				}
			}
			continue
		}
		for _, f := range w.Families {
			if f == role {
				return true
			}
		}
	}
	return false
}
