package domain

import (
	"fmt"
	"math"
	"strings"
)

// ATS readability policy: how an applicant tracking system (ATS) would parse a
// resume, as pass/warn/fail checks and a 0–100 score. The report holds no
// resume text or contact values, so it can be stored; what the ATS would
// actually read (the text and the contact values) is returned as an ATSView,
// which is never stored.

// ATS check outcomes.
const (
	ATSPass = "pass"
	ATSWarn = "warn"
	ATSFail = "fail"
)

// DocFacts are layout facts about the uploaded file, gathered while
// extracting its text. Zero values mean "not applicable or unknown".
type DocFacts struct {
	Format           string // "pdf", "docx", "txt" or "md"
	Pages            int    // PDF pages
	Tables           int    // Word tables
	TextBoxes        int    // Word text boxes and shapes with text
	MultiColumn      bool   // a Word section laid out in columns
	HeaderFooterText string // text in Word headers and footers (transient)
	MarkdownMarks    int    // Markdown syntax lines in a .md file
}

// ATSCheck is one line of the report.
type ATSCheck struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // ATSPass, ATSWarn or ATSFail
	Detail string `json:"detail"`
}

// ATSSection is a standard resume section and whether its heading was found.
type ATSSection struct {
	Name  string `json:"name"`
	Found bool   `json:"found"`
}

// ATSField is a contact field and whether the ATS could find it.
type ATSField struct {
	Label string `json:"label"`
	Found bool   `json:"found"`
}

// ATSStats are counts from the parsed text.
type ATSStats struct {
	Words      int `json:"words"`
	Lines      int `json:"lines"`
	Bullets    int `json:"bullets"`
	DateRanges int `json:"dateRanges"`
	Quantified int `json:"quantified"` // lines with a measurable result
	Pages      int `json:"pages"`
}

// ATSReport is the storable ATS analysis.
type ATSReport struct {
	Score    int          `json:"score"` // 0–100: share of checks passed, warnings counting half
	Format   string       `json:"format"`
	Checks   []ATSCheck   `json:"checks"`
	Sections []ATSSection `json:"sections"`
	Contact  []ATSField   `json:"contact"`
	Stats    ATSStats     `json:"stats"`
}

// ATSView is what the ATS would read: the parsed text and contact values.
// It's personal data, returned once at upload and never stored.
type ATSView struct {
	Text    string
	Contact map[string]string // ATSField label → value
}

const maxViewRunes = 50_000

// AnalyzeATS builds the report and view for a resume's text. skills is how
// many catalog skills the resume names.
func AnalyzeATS(text string, facts DocFacts, skills int) (ATSReport, ATSView) {
	text = normalizeATSText(text)
	p := parseATS(text)
	r := ATSReport{Format: facts.Format, Sections: p.sections, Contact: p.fields(), Stats: p.stats}
	r.Stats.Pages = facts.Pages
	r.Checks = atsChecks(p, facts, skills)
	r.Score = atsScore(r.Checks)
	view := ATSView{Text: truncateRunesText(text, maxViewRunes), Contact: p.contact}
	return r, view
}

// WithSkillCount re-runs the checks that depend on the skill count (the
// "Skill keywords" check) and the score, after the user corrects the skills.
// The rest reads the resume text, which isn't stored, and can't change with
// an edit. A report without checks (read by older rules) stays as it is.
func (r ATSReport) WithSkillCount(skills int) ATSReport {
	if len(r.Checks) == 0 {
		return r
	}
	checks := make([]ATSCheck, len(r.Checks))
	for i, c := range r.Checks {
		if c.ID == "keywords" {
			c = keywordsCheck(skills)
		}
		checks[i] = c
	}
	r.Checks = checks
	r.Score = atsScore(checks)
	return r
}

func atsChecks(p atsParse, facts DocFacts, skills int) []ATSCheck {
	checks := []ATSCheck{
		readableCheck(p.stats.Words),
		fieldCheck("email", "Email address", p.contact[fieldEmail], ATSFail),
		fieldCheck("phone", "Phone number", p.contact[fieldPhone], ATSWarn),
		linkCheck(p.contact),
		sectionsCheck(p.sections),
		datesCheck(p),
		lengthCheck(p.stats.Words),
		quantifiedCheck(p.stats.Quantified),
		keywordsCheck(skills),
		symbolsCheck(p.oddRunes),
	}
	checks = append(checks, layoutChecks(p, facts)...)
	return checks
}

func atsScore(checks []ATSCheck) int {
	points := 0.0
	for _, c := range checks {
		switch c.Status {
		case ATSPass:
			points++
		case ATSWarn:
			points += 0.5
		}
	}
	return int(math.Round(100 * points / float64(len(checks))))
}

func check(id, title, status, detail string) ATSCheck {
	return ATSCheck{ID: id, Title: title, Status: status, Detail: detail}
}

func readableCheck(words int) ATSCheck {
	const title = "Text can be read"
	switch {
	case words >= 100:
		return check("readable", title, ATSPass, fmt.Sprintf("%d words were extracted.", words))
	case words >= 40:
		return check("readable", title, ATSWarn, fmt.Sprintf("Only %d words were extracted. Text inside images or graphics is invisible to an ATS.", words))
	}
	return check("readable", title, ATSFail, fmt.Sprintf("Only %d words were extracted. Most of this resume is likely images or graphics an ATS can't read.", words))
}

func fieldCheck(id, title, value, missing string) ATSCheck {
	if value != "" {
		return check(id, title, ATSPass, "Found.")
	}
	return check(id, title, missing, "Not found in the body text. Recruiters may be unable to contact you.")
}

func linkCheck(contact map[string]string) ATSCheck {
	if contact[fieldLinkedIn] != "" || contact[fieldGitHub] != "" || contact[fieldWebsite] != "" {
		return check("links", "Profile links", ATSPass, "A LinkedIn, GitHub or portfolio link was found.")
	}
	return check("links", "Profile links", ATSWarn, "No LinkedIn, GitHub or portfolio link found. Write it out as plain text, e.g. linkedin.com/in/yourname.")
}

func sectionsCheck(sections []ATSSection) ATSCheck {
	var missing []string
	for _, s := range sections {
		if !s.Found && coreSections[s.Name] {
			missing = append(missing, s.Name)
		}
	}
	const title = "Standard section headings"
	switch len(missing) {
	case 0:
		return check("sections", title, ATSPass, "Experience, Education and Skills headings were found.")
	case 1:
		return check("sections", title, ATSWarn, "Missing a "+missing[0]+" heading. ATS parsers file content by standard headings.")
	}
	return check("sections", title, ATSFail, "Missing headings: "+strings.Join(missing, ", ")+". ATS parsers file content by standard headings.")
}

func datesCheck(p atsParse) ATSCheck {
	const title = "Employment dates"
	switch {
	case p.stats.DateRanges == 0:
		return check("dates", title, ATSWarn, "No date ranges (e.g. \"Jan 2021 – Present\") found. An ATS uses them to compute experience.")
	case len(p.dateFormats) > 1:
		return check("dates", title, ATSWarn, fmt.Sprintf("%d date ranges, in mixed formats (%s). Use one format throughout.",
			p.stats.DateRanges, strings.Join(p.dateFormats, ", ")))
	}
	return check("dates", title, ATSPass, fmt.Sprintf("%d date ranges in a consistent format.", p.stats.DateRanges))
}

func lengthCheck(words int) ATSCheck {
	switch {
	case words < 300:
		return check("length", "Length", ATSWarn, fmt.Sprintf("%d words is short. Most resumes have 400–1,000.", words))
	case words > 1100:
		return check("length", "Length", ATSWarn, fmt.Sprintf("%d words is long. Most resumes have 400–1,000.", words))
	}
	return check("length", "Length", ATSPass, fmt.Sprintf("%d words.", words))
}

func quantifiedCheck(n int) ATSCheck {
	if n >= 3 {
		return check("quantified", "Measurable results", ATSPass, fmt.Sprintf("%d lines include numbers, percentages or amounts.", n))
	}
	return check("quantified", "Measurable results", ATSWarn, fmt.Sprintf("Only %d lines include numbers. Quantified results (\"cut latency 40%%\") rank and read better.", n))
}

func keywordsCheck(skills int) ATSCheck {
	switch {
	case skills >= 8:
		return check("keywords", "Skill keywords", ATSPass, fmt.Sprintf("%d recognized skills.", skills))
	case skills >= 3:
		return check("keywords", "Skill keywords", ATSWarn, fmt.Sprintf("Only %d recognized skills. ATS ranking leans on exact skill names.", skills))
	}
	return check("keywords", "Skill keywords", ATSFail, fmt.Sprintf("Only %d recognized skills. ATS ranking leans on exact skill names.", skills))
}

func symbolsCheck(odd int) ATSCheck {
	if odd == 0 {
		return check("symbols", "Readable characters", ATSPass, "No icons or unreadable symbols.")
	}
	return check("symbols", "Readable characters", ATSWarn, fmt.Sprintf("%d icons or symbols an ATS may drop or garble. Use plain words (\"Phone:\") instead.", odd))
}
