package domain

import (
	"regexp"
	"strings"
)

var (
	onsiteOnly  = regexp.MustCompile(`(?i)\b(on-?site|in[- ]office|in[- ]person)\b`)
	remoteWords = regexp.MustCompile(`(?i)\b(remote|hybrid|wfh|work from home)\b`)
)

// IsRemoteFriendly: the job must be Remote or Hybrid, and its title must not
// say it is on-site only (some boards list on-site roles in remote feeds).
func IsRemoteFriendly(j Job) bool {
	if !remoteWords.MatchString(j.WorkplaceType) {
		return false
	}
	return !(onsiteOnly.MatchString(j.Title) && !remoteWords.MatchString(j.Title))
}

// MatchesLocation narrows results within the US by the user's location box
// ("California"). Remote jobs open to the whole US match any US location, and
// "USA" itself adds nothing.
func MatchesLocation(j Job, location string) bool {
	location = strings.TrimSpace(location)
	if location == "" || IsUSAlias(location) {
		return true
	}
	needle := strings.ToLower(location)
	return strings.Contains(strings.ToLower(j.Location), needle) ||
		strings.ToLower(j.WorkplaceType) == needle ||
		IsNationwideUS(j.Location) ||
		(j.WorkplaceType == "Remote" && isPlaceless(j.Location) && IsUSJob(j))
}
