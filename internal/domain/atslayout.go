package domain

import (
	"fmt"
	"strings"
)

// File-layout checks for the ATS report, from the extractor's DocFacts.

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
