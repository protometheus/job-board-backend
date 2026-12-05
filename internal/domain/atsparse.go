package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Parsing for the ATS report: contact details, section headings, dates and
// line statistics, read from the plain text the way a simple ATS parser would.

// Contact field labels, in display order.
const (
	fieldName     = "Name"
	fieldEmail    = "Email"
	fieldPhone    = "Phone"
	fieldLocation = "Location"
	fieldLinkedIn = "LinkedIn"
	fieldGitHub   = "GitHub"
	fieldWebsite  = "Website"
)

var contactFields = []string{fieldName, fieldEmail, fieldPhone, fieldLocation, fieldLinkedIn, fieldGitHub, fieldWebsite}

var (
	emailRe    = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	phoneRe    = regexp.MustCompile(`(?:\+?1[\s.-]?)?\(?\b\d{3}\)?[\s.-]?\d{3}[\s.-]?\d{4}\b|\+\d{1,3}[\s.-]?\d[\d\s.-]{6,14}\d`)
	linkedInRe = regexp.MustCompile(`(?i)\b(?:https?://)?(?:www\.)?linkedin\.com/in/[\w-]+`)
	gitHubRe   = regexp.MustCompile(`(?i)\b(?:https?://)?(?:www\.)?github\.com/[\w-]+`)
	websiteRe  = regexp.MustCompile(`(?i)\bhttps?://[^\s,;)]+|\b[\w-]+\.(?:dev|io|me|tech|site|app)\b(?:/[^\s,;)]*)?`)
	locationRe = regexp.MustCompile(`\b[A-Z][A-Za-z.]+(?: [A-Z][A-Za-z.]+)*, (?:A[KLRZ]|C[AOT]|D[CE]|FL|GA|HI|I[ADLN]|K[SY]|LA|M[ADEINOST]|N[CDEHJMVY]|O[HKR]|PA|RI|S[CD]|T[NX]|UT|V[AT]|W[AIVY])\b`)
	nameRe     = regexp.MustCompile(`^[A-Z][A-Za-z'.-]+(?: [A-Z][A-Za-z'.-]+){1,3}$`)

	monthDate = `(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Sept|Oct|Nov|Dec)[a-z]*\.?\s+\d{4}`
	slashDate = `\d{1,2}/\d{4}`
	yearDate  = `\d{4}`
	anyDate   = `(?:` + monthDate + `|` + slashDate + `|` + yearDate + `)`
	rangeRe   = regexp.MustCompile(`(?i)\b(` + anyDate + `)\s*(?:-|–|—|to)\s*(?:` + anyDate + `|present|current|now)\b`)
	monthRe   = regexp.MustCompile(`(?i)^` + monthDate + `$`)
	slashRe   = regexp.MustCompile(`^` + slashDate + `$`)

	bulletRe     = regexp.MustCompile(`^(?:[•●▪◦‣∙·*–-]|\d{1,2}[.)])\s`)
	quantifiedRe = regexp.MustCompile(`\d+(?:\.\d+)?\s*%|\$\s?\d|\b\d+(?:\.\d+)?[kKmMbB]?\+?\s+(?:users|customers|clients|requests|services|engineers|people|teams|projects|countries|ms|hours|days|weeks)\b|\b\d+x\b`)
	blankRunRe   = regexp.MustCompile(`\n{3,}`)
)

// Standard sections and the headings that name them; core ones are required.
var sectionHeadings = []struct {
	name     string
	headings []string
}{
	{"Summary", []string{"summary", "professional summary", "profile", "professional profile", "about me", "objective", "career objective"}},
	{"Experience", []string{"experience", "work experience", "professional experience", "employment history", "employment", "work history", "career history"}},
	{"Education", []string{"education", "education and training", "academic background", "academics"}},
	{"Skills", []string{"skills", "technical skills", "core skills", "core competencies", "competencies", "technologies", "tech stack", "skills and tools"}},
	{"Projects", []string{"projects", "personal projects", "selected projects", "key projects"}},
	{"Certifications", []string{"certifications", "certificates", "licenses and certifications", "certifications and licenses"}},
}

var coreSections = map[string]bool{"Experience": true, "Education": true, "Skills": true}

type atsParse struct {
	contact     map[string]string
	sections    []ATSSection
	stats       ATSStats
	dateFormats []string
	oddRunes    int
}

func (p atsParse) fields() []ATSField {
	out := make([]ATSField, len(contactFields))
	for i, f := range contactFields {
		out[i] = ATSField{Label: f, Found: p.contact[f] != ""}
	}
	return out
}

// normalizeATSText trims trailing spaces and collapses runs of blank lines,
// which PDF extraction produces, so the view reads like the parsed text.
func normalizeATSText(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRightFunc(l, unicode.IsSpace)
	}
	return strings.TrimSpace(blankRunRe.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

func parseATS(text string) atsParse {
	p := atsParse{contact: contactOf(text), sections: sectionsOf(text)}
	formats := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		p.stats.Lines++
		if bulletRe.MatchString(t) {
			p.stats.Bullets++
		}
		ranges := rangeRe.FindAllStringSubmatch(t, -1)
		p.stats.DateRanges += len(ranges)
		for _, m := range ranges {
			formats[dateFormat(m[1])] = true
		}
		if len(ranges) == 0 && quantifiedRe.MatchString(t) {
			p.stats.Quantified++
		}
	}
	p.stats.Words = len(strings.Fields(text))
	for f := range formats {
		p.dateFormats = append(p.dateFormats, f)
	}
	sort.Strings(p.dateFormats)
	p.oddRunes = countOddRunes(text)
	return p
}

func dateFormat(start string) string {
	switch {
	case monthRe.MatchString(start):
		return "Month YYYY"
	case slashRe.MatchString(start):
		return "MM/YYYY"
	}
	return "YYYY"
}

func contactOf(text string) map[string]string {
	c := map[string]string{
		fieldEmail:    emailRe.FindString(text),
		fieldLinkedIn: linkedInRe.FindString(text),
		fieldGitHub:   gitHubRe.FindString(text),
		fieldLocation: locationRe.FindString(text),
	}
	for _, m := range phoneRe.FindAllString(text, -1) {
		if !rangeRe.MatchString(m) { // "2019 - 2021" is a date range, not a phone
			c[fieldPhone] = strings.TrimSpace(m)
			break
		}
	}
	for _, m := range websiteRe.FindAllString(text, -1) {
		if !linkedInRe.MatchString(m) && !gitHubRe.MatchString(m) {
			c[fieldWebsite] = m
			break
		}
	}
	// An ATS takes the first line as the name when it looks like one.
	for _, line := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			if nameRe.MatchString(t) {
				c[fieldName] = t
			}
			break
		}
	}
	return c
}

// sectionsOf finds standard headings: a short line that is a heading, or a
// line that starts with one followed by a colon ("Skills: Go, Python").
func sectionsOf(text string) []ATSSection {
	found := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		t := strings.ToLower(strings.TrimSpace(strings.Trim(line, " \t:|•*#=-_")))
		if t == "" {
			continue
		}
		head, _, hasColon := strings.Cut(t, ":")
		for _, s := range sectionHeadings {
			for _, h := range s.headings {
				if t == h || (hasColon && head == h) {
					found[s.name] = true
				}
			}
		}
	}
	out := make([]ATSSection, len(sectionHeadings))
	for i, s := range sectionHeadings {
		out[i] = ATSSection{Name: s.name, Found: found[s.name]}
	}
	return out
}

// countOddRunes counts icon-font glyphs, emoji, dingbats and replacement
// characters: things ATS parsers drop or garble.
func countOddRunes(text string) int {
	n := 0
	for _, r := range text {
		switch {
		case r == utf8.RuneError,
			r >= 0xE000 && r <= 0xF8FF, // private use (icon fonts)
			r >= 0x2600 && r <= 0x27BF, // symbols and dingbats
			r >= 0x1F300 && r <= 0x1FAFF:
			n++
		}
	}
	return n
}

// layoutChecks reports file-format problems an ATS parser trips over.
func layoutChecks(p atsParse, facts DocFacts) []ATSCheck {
	var checks []ATSCheck
	switch facts.Format {
	case "docx":
		checks = append(checks, docxLayoutCheck(facts), headerContactCheck(p, facts))
	case "pdf":
		if facts.Pages > 2 {
			checks = append(checks, check("pages", "Page count", ATSWarn, fmt.Sprintf("%d pages. Keep it to one or two.", facts.Pages)))
		} else {
			checks = append(checks, check("pages", "Page count", ATSPass, fmt.Sprintf("%d page(s).", facts.Pages)))
		}
	case "md":
		if facts.MarkdownMarks > 0 {
			checks = append(checks, check("format", "File format", ATSWarn,
				fmt.Sprintf("%d lines carry Markdown symbols (#, *, **) an ATS reads literally. Upload a PDF or Word file.", facts.MarkdownMarks)))
		}
	}
	return checks
}

func docxLayoutCheck(facts DocFacts) ATSCheck {
	var issues []string
	if facts.Tables > 0 {
		issues = append(issues, fmt.Sprintf("%d table(s)", facts.Tables))
	}
	if facts.TextBoxes > 0 {
		issues = append(issues, fmt.Sprintf("%d text box(es)", facts.TextBoxes))
	}
	if facts.MultiColumn {
		issues = append(issues, "a multi-column layout")
	}
	if len(issues) == 0 {
		return check("layout", "Simple layout", ATSPass, "No tables, text boxes or columns.")
	}
	return check("layout", "Simple layout", ATSWarn, "Uses "+strings.Join(issues, ", ")+
		". Many ATS parsers skip or scramble content laid out this way.")
}

func headerContactCheck(p atsParse, facts DocFacts) ATSCheck {
	hf := facts.HeaderFooterText
	inHeader := emailRe.MatchString(hf) || phoneRe.MatchString(hf)
	if inHeader && p.contact[fieldEmail] == "" {
		return check("header", "Contact info in the body", ATSFail,
			"Your email or phone is only in the page header or footer, which many ATS parsers ignore. Move it into the body.")
	}
	return check("header", "Contact info in the body", ATSPass, "Contact details are in the main text.")
}

func truncateRunesText(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
