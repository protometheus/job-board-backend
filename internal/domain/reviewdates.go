package domain

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reviewDateRe = regexp.MustCompile(`(?i)\b(?:(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*\.?\s+(\d{4})|(\d{1,2})/(\d{4}))\b`)
	monthNames   = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
)

type resumeDate struct {
	start, end int
	month      int // 1–12
	year       string
	slash      bool // MM/YYYY rather than "Month YYYY"
}

// dateFormatFindings rewrites the dates of date ranges into the style most of
// them use ("Jan 2020" or "01/2020"; ties go to the month name). Years alone
// can't be converted and are left out.
func dateFormatFindings(text string) []finding {
	var dates []resumeDate
	slashes := 0
	for _, r := range rangeRe.FindAllStringIndex(text, -1) {
		for _, m := range reviewDateRe.FindAllStringSubmatchIndex(text[r[0]:r[1]], -1) {
			d := resumeDate{start: r[0] + m[0], end: r[0] + m[1]}
			if m[2] >= 0 {
				name := strings.ToLower(text[r[0]+m[2] : r[0]+m[3]])
				for i, n := range monthNames {
					if strings.ToLower(n) == name {
						d.month = i + 1
					}
				}
				d.year = text[r[0]+m[4] : r[0]+m[5]]
			} else {
				fmt.Sscanf(text[r[0]+m[6]:r[0]+m[7]], "%d", &d.month)
				d.year, d.slash = text[r[0]+m[8]:r[0]+m[9]], true
				slashes++
			}
			if d.month >= 1 && d.month <= 12 {
				dates = append(dates, d)
			} else if d.slash {
				slashes--
			}
		}
	}
	useSlash := slashes > len(dates)-slashes
	var out []finding
	for _, d := range dates {
		if d.slash == useSlash {
			continue
		}
		want := fmt.Sprintf("%s %s", monthNames[d.month-1], d.year)
		style := "month names (Jan 2020)"
		if useSlash {
			want, style = fmt.Sprintf("%02d/%s", d.month, d.year), "numbers (01/2020)"
		}
		out = append(out, finding{rule: RuleDateFormat, title: "Use one date format",
			detail: "Most dates here use " + style + "; write this one the same way.",
			start:  d.start, end: d.end, replacement: replaceWith(want)})
	}
	return out
}
