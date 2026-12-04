package boards

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

// Employers often paste their application form link into a posting. Only links
// to known applicant tracking systems count, so a careers home page, privacy
// notice or company blog is never mistaken for the application.
var (
	httpsLink = regexp.MustCompile(`https://[^\s"'<>]+`)
	atsHosts  = map[string]bool{
		"jobs.lever.co": true, "boards.greenhouse.io": true, "job-boards.greenhouse.io": true,
		"jobs.ashbyhq.com": true, "apply.workable.com": true, "jobs.smartrecruiters.com": true,
		"ats.rippling.com": true, "jobs.jobvite.com": true,
	}
	atsSuffixes = []string{".applytojob.com", ".recruitee.com", ".myworkdayjobs.com", ".breezy.hr",
		".bamboohr.com", ".teamtailor.com", ".pinpointhq.com"}
)

// applyURLFrom returns the first applicant-tracking-system link in a
// posting's HTML or text, or "" if there is none.
func applyURLFrom(description string) string {
	for _, raw := range httpsLink.FindAllString(html.UnescapeString(description), -1) {
		link := safeURL(strings.TrimRight(raw, ".,;:)]!?"))
		if link == "" {
			continue
		}
		if u, err := url.Parse(link); err == nil && isATSHost(strings.ToLower(u.Hostname())) && strings.Trim(u.Path, "/") != "" {
			return link
		}
	}
	return ""
}

func isATSHost(host string) bool {
	if atsHosts[host] {
		return true
	}
	for _, suffix := range atsSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}
