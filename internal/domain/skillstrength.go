package domain

import (
	"regexp"
	"strings"
)

// Resume skill strength policy: how firmly a resume shows a skill, from where
// it names it. The match multiplies the credit a job skill earns by the
// strength of the resume skill behind it (strengthCredit).
//
//   - Strong (1): named in the Experience or Projects section, so it was used.
//   - Normal (1): named only elsewhere, typically a Skills list. Skills the
//     user adds by hand are normal too. Listing a skill is no weaker evidence
//     than using it in a bullet, so it earns full credit; the strength is
//     still recorded so the UI can show where a skill came from.
//   - Weak (0.6): named only after a "familiar with", "exposure to", "basic
//     knowledge of", "currently learning" phrase (to the end of that line), on
//     a line starting "Familiar", "Exposure", "Basic", "Beginner" or "Learning",
//     or in the lines under a bare "Familiar with:" line up to a blank line or
//     the next heading. A weak mention never outweighs a normal or strong one.
//   - Sections come from the ATS heading detection (sectionHeadingOf). A
//     resume with no Experience or Projects heading can't be told apart, so
//     its text outside a Skills section counts as strong.
//   - No strength recorded (a profile built before strengths, or a test
//     profile) earns full credit: a missing signal doesn't hurt.

// Skill strengths, as stored on SkillHit.Strength.
const (
	StrengthStrong = "strong"
	StrengthNormal = "normal"
	StrengthWeak   = "weak"
)

var strengthCredits = map[string]float64{StrengthStrong: 1, StrengthNormal: 1, StrengthWeak: 0.6}

// strengthCredit is the share of a job skill's weight a resume skill of this
// strength earns; unknown strength earns it all.
func strengthCredit(strength string) float64 {
	if c, ok := strengthCredits[strength]; ok {
		return c
	}
	return 1
}

// weakMarker finds where a line starts to name skills only faintly.
var weakMarker = regexp.MustCompile(`^[\s\-•*·]*(?:familiar|exposure|exposed|basics?|beginner|learning)\b|` +
	`\b(?:familiar(?:ity)? with|exposure to|exposed to|basic (?:knowledge|understanding|familiarity|experience) (?:of|with|in)|basics of|currently learning|now learning)\b`)

// skillStrengths gives each catalog skill in a resume its strength.
func skillStrengths(text string) map[string]string {
	lines := strings.Split(text, "\n")
	hasWork := false
	for _, l := range lines {
		if name, _, ok := sectionHeadingOf(l); ok && (name == "Experience" || name == "Projects") {
			hasWork = true
		}
	}
	var strong, normal, weak strings.Builder
	section, weakBlock := "", false
	for _, line := range lines {
		if name, rest, ok := sectionHeadingOf(line); ok {
			section, weakBlock, line = name, false, rest
		}
		if strings.TrimSpace(line) == "" {
			weakBlock = false
			continue
		}
		plain, faint := line, ""
		if weakBlock {
			plain, faint = "", line
		} else if loc := weakMarker.FindStringIndex(asciiLower(line)); loc != nil {
			plain, faint = line[:loc[0]], line[loc[0]:]
			// A bare "Familiar with:" makes the lines under it weak.
			weakBlock = strings.TrimSpace(plain) == "" && strings.HasSuffix(strings.TrimSpace(faint), ":") &&
				len(strings.Fields(faint)) <= 4
		}
		dest := &normal
		if section == "Experience" || section == "Projects" || (!hasWork && section != "Skills") {
			dest = &strong
		}
		dest.WriteString(plain + "\n")
		weak.WriteString(faint + "\n")
	}
	out := map[string]string{}
	for _, s := range []struct {
		text, strength string
	}{{weak.String(), StrengthWeak}, {normal.String(), StrengthNormal}, {strong.String(), StrengthStrong}} {
		for _, h := range FindSkills(s.text) {
			out[h.Name] = s.strength
		}
	}
	return out
}
