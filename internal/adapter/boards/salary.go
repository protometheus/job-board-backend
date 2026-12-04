package boards

import (
	"regexp"
	"strconv"
	"strings"
)

// salaryRange finds a dollar range in posting text: "$120,000 - $150,000",
// "$120k–150k", "USD 150 to 180K", "$60-$80/hr". A lone figure is ignored, since
// it is as likely to be funding or a bonus as pay.
var salaryRange = regexp.MustCompile(`(?i)(?:\$|\busd\s?)\s?(\d{1,3}(?:,\d{3})+|\d+(?:\.\d+)?)\s?(k)?\s*(?:-|–|—|to)\s*` +
	`(?:\$|usd\s?)?\s?(\d{1,3}(?:,\d{3})+|\d+(?:\.\d+)?)\s?(k)?\b(?:\s*usd)?` +
	`(\s*(?:/\s?(?:hr|hour|h)\b|per\s+hour|an\s+hour|hourly))?`)

// salaryFromText formats the first plausible pay range in text, or "" if none.
func salaryFromText(text string) string {
	for _, m := range salaryRange.FindAllStringSubmatch(text, -1) {
		lo, hi := salaryNumber(m[1]), salaryNumber(m[3])
		if m[4] != "" {
			hi *= 1000
			if m[2] != "" || lo < 1000 { // "$150-180k" shares the k
				lo *= 1000
			}
		} else if m[2] != "" {
			lo *= 1000
		}
		if lo <= 0 || hi < lo {
			continue
		}
		hourly := m[5] != ""
		switch {
		case hourly && lo >= 10 && hi <= 500:
			return formatSalary(lo, hi, "", "hourly")
		case !hourly && lo >= 15000 && hi <= 1000000:
			return formatSalary(lo, hi, "", "annual")
		}
	}
	return ""
}

func salaryNumber(s string) float64 {
	n, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if err != nil {
		return 0
	}
	return n
}
