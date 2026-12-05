// Package boards adapts public job board APIs and feeds into domain.Jobs.
// Each provider implements usecase.JobSource. All network access goes through
// Client (host allowlist, timeouts, size caps) and every record is sanitized
// by newJob before it leaves this package.
package boards

import (
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

const descriptionMax = 10_000

var (
	tags          = regexp.MustCompile(`<[^>]*>`)
	whitespace    = regexp.MustCompile(`\s+`)
	breakTag      = regexp.MustCompile(`(?i)<br\s*/?>`)
	listItem      = regexp.MustCompile(`(?i)<li[^>]*>`)
	blockTag      = regexp.MustCompile(`(?i)</?(p|div|h[1-6]|ul|ol|tr|table|section|article|blockquote|header|footer)[^>]*>`)
	inlineSpaces  = regexp.MustCompile(`[ \t\f\v\x{00a0}]+`)
	spacedNewline = regexp.MustCompile(` *\n *`)
	manyNewlines  = regexp.MustCompile(`\n{3,}`)
	// RE2 has no backreferences, so each dangerous element is removed separately.
	dropElements = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<script\b.*?</script>`),
		regexp.MustCompile(`(?is)<style\b.*?</style>`),
		regexp.MustCompile(`(?is)<iframe\b.*?</iframe>`),
		regexp.MustCompile(`(?is)<noscript\b.*?</noscript>`),
	}
)

func truncate(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	return string([]rune(s)[:maxRunes])
}

// cleanText strips tags, decodes entities, collapses whitespace and caps length (single line).
func cleanText(s string, maxRunes int) string {
	s = html.UnescapeString(tags.ReplaceAllString(s, " "))
	return truncate(strings.TrimSpace(whitespace.ReplaceAllString(s, " ")), maxRunes)
}

// htmlToText turns an HTML description into readable plain text, keeping
// paragraph breaks and list bullets and dropping every tag, script and style.
// Clients render it as text, so it can never execute.
func htmlToText(s string) string {
	if s == "" {
		return ""
	}
	for _, re := range dropElements {
		s = re.ReplaceAllString(s, " ")
	}
	s = breakTag.ReplaceAllString(s, "\n")
	s = listItem.ReplaceAllString(s, "\n• ")
	s = blockTag.ReplaceAllString(s, "\n")
	s = html.UnescapeString(tags.ReplaceAllString(s, ""))
	s = inlineSpaces.ReplaceAllString(s, " ")
	s = spacedNewline.ReplaceAllString(s, "\n")
	s = manyNewlines.ReplaceAllString(s, "\n\n")
	return truncate(strings.TrimSpace(s), descriptionMax)
}

// safeURL accepts only absolute https URLs; anything else (javascript:, http:, junk) becomes "".
func safeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.String()
}

var timeLayouts = []string{
	time.RFC3339Nano, time.RFC3339, time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST", "2006-01-02 15:04:05", "2006-01-02",
}

// parseTime reads ISO 8601 / RFC 822 strings; ISO without a zone is UTC.
func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", s, time.UTC); err == nil {
		return t
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func unixSeconds(sec float64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(math.Round(sec * 1000))).UTC()
}

var salaryPeriods = map[string]string{"annual": "/yr", "yearly": "/yr", "year": "/yr", "monthly": "/mo",
	"month": "/mo", "hourly": "/hr", "hour": "/hr"}

// usdPayBounds are plausible US-dollar amounts per period. A figure outside
// them (Remote OK has sent salary_min 960 for a yearly range) is a data error,
// so the job is treated as having no salary rather than a wrong one.
var usdPayBounds = map[string][2]float64{"/yr": {10000, 2000000}, "/mo": {800, 200000}, "/hr": {7, 1000}}

// formatSalary renders "$120K – $150K/yr" from numbers; "" when unknown or implausible.
func formatSalary(lo, hi float64, currency, period string) string {
	if lo <= 0 && hi <= 0 {
		return ""
	}
	suffix := salaryPeriods[strings.ToLower(period)]
	if b, ok := usdPayBounds[suffix]; ok && (currency == "" || currency == "USD") {
		top := math.Max(lo, hi)
		if top < b[0] || top > b[1] || (lo > 0 && lo < b[0]) {
			return ""
		}
	}
	format := func(n float64) string {
		if n >= 1000 {
			return fmt.Sprintf("%dK", int(math.Round(n/1000)))
		}
		return fmt.Sprintf("%g", n)
	}
	prefix := "$"
	if currency != "" && currency != "USD" {
		prefix = currency + " "
	}
	out := prefix + format(math.Max(lo, hi))
	if lo > 0 && hi > 0 && lo != hi {
		out = prefix + format(lo) + " – " + prefix + format(hi)
	} else if lo > 0 {
		out = prefix + format(lo)
	}
	return out + suffix
}

// rawJob is a provider's mapping of one record, before sanitizing.
type rawJob struct {
	ID, Title, Company, Location, WorkplaceType, Salary, URL string
	ApplyURL                                                 string // the board's own apply page, if it has one
	Description                                              string // HTML allowed
	PostedAt                                                 time.Time
	Tags                                                     []string
}

// newJob sanitizes a provider record into a domain.Job. ok is false for
// records without an id, title or safe URL.
func newJob(board domain.Board, r rawJob) (domain.Job, bool) {
	id, title, link := cleanText(r.ID, 200), cleanText(r.Title, 200), safeURL(r.URL)
	if id == "" || title == "" || link == "" {
		return domain.Job{}, false
	}
	tagsOut := make([]string, 0, len(r.Tags))
	for _, t := range r.Tags {
		if t = cleanText(t, 40); t != "" && len(tagsOut) < 10 {
			tagsOut = append(tagsOut, t)
		}
	}
	description := htmlToText(r.Description)
	company := cleanText(r.Company, 120)
	salary := cleanText(r.Salary, 60)
	apply := applyURLFrom(r.Description)
	if apply == "" {
		apply = safeURL(r.ApplyURL)
	}
	if apply == "" {
		apply = link
	}
	if salary == "" {
		salary = salaryFromText(description)
	}
	search := strings.ToLower(strings.Join([]string{title, company, strings.Join(tagsOut, " "), truncate(description, 3000)}, " "))
	return domain.Job{
		ID: board.ID + ":" + id, Source: board.ID, SourceName: board.Name,
		Title: title, Company: company, Location: cleanText(r.Location, 200),
		WorkplaceType: cleanText(r.WorkplaceType, 20), PostedAt: r.PostedAt, Salary: salary,
		Tags: tagsOut, URL: link, ApplyURL: apply, Description: description, SearchText: search,
	}, true
}

// mapAll sanitizes many records, dropping unusable ones.
func mapAll[T any](board domain.Board, records []T, mapper func(T) rawJob) []domain.Job {
	out := make([]domain.Job, 0, len(records))
	for _, rec := range records {
		if j, ok := newJob(board, mapper(rec)); ok {
			out = append(out, j)
		}
	}
	return out
}
