package domain

import (
	"regexp"
	"strings"
)

// US-only policy: every result must be explicitly open to the United States.
// Boards describe eligibility as free text ("USA Only", "Canada, United
// States", "Austin, TX", "Maine"). "Worldwide"/"Anywhere" alone is not
// US-specific, and "Latin America" merely contains the word "America".

var (
	notUSRegions = regexp.MustCompile(`(?i)\b(latin|south|central)\s+america\b`)
	// Matched as a whole word (letters only on the boundary) so "U.S." works.
	usWord   = regexp.MustCompile(`(?i)usa|u\.s\.(a\.)?|us|united states( of america)?|north america|americas|america`)
	usStates = regexp.MustCompile(`(?i)\b(Alabama|Alaska|Arizona|Arkansas|California|Colorado|Connecticut|Delaware|Florida|` +
		`Georgia|Hawaii|Idaho|Illinois|Indiana|Iowa|Kansas|Kentucky|Louisiana|Maine|Maryland|Massachusetts|Michigan|` +
		`Minnesota|Mississippi|Missouri|Montana|Nebraska|Nevada|New Hampshire|New Jersey|New Mexico|New York|` +
		`North Carolina|North Dakota|Ohio|Oklahoma|Oregon|Pennsylvania|Rhode Island|South Carolina|South Dakota|` +
		`Tennessee|Texas|Utah|Vermont|Virginia|Washington|West Virginia|Wisconsin|Wyoming|District of Columbia)\b`)
	// "Austin, TX". Case-sensitive so ordinary words ("in", "or", "me") never match.
	usStateCodes = regexp.MustCompile(`,\s*(AL|AK|AZ|AR|CA|CO|CT|DE|FL|GA|HI|ID|IL|IN|IA|KS|KY|LA|ME|MD|MA|MI|MN|MS|MO|` +
		`MT|NE|NV|NH|NJ|NM|NY|NC|ND|OH|OK|OR|PA|RI|SC|SD|TN|TX|UT|VT|VA|WA|WV|WI|WY|DC)\b`)
	usCities = regexp.MustCompile(`(?i)\b(san francisco|new york city|nyc|los angeles|seattle|boston|chicago|austin|denver|atlanta|silicon valley|bay area)\b`)

	regionSegment = regexp.MustCompile(`(?i)^(usa?|u\.s\.(a\.)?|united states( of america)?|america|americas|north america|` +
		`canada|mexico|latam|latin america|south america|europe|emea|apac|uk|worldwide|anywhere)( only| timezones?)?$`)
	segmentSplit = regexp.MustCompile(`[,;/|]+`)
	spaces       = regexp.MustCompile(`\s+`)
	usAlias      = regexp.MustCompile(`(?i)^(usa?|u\.s\.a?\.?|united states( of america)?|america)$`)
)

// IsUSLocation reports whether a location text explicitly includes the US.
func IsUSLocation(location string) bool {
	if strings.TrimSpace(location) == "" {
		return false
	}
	text := notUSRegions.ReplaceAllString(location, " ")
	return containsBounded(usWord, text, isASCIILetter) ||
		usStates.MatchString(text) || usStateCodes.MatchString(text) || usCities.MatchString(text)
}

// IsNationwideUS reports whether a US-eligible location isn't tied to a
// particular state or city ("USA Only", "Canada, United States"), so it is
// open to someone anywhere in the US.
func IsNationwideUS(location string) bool {
	if !IsUSLocation(location) {
		return false
	}
	for _, seg := range segmentSplit.Split(location, -1) {
		seg = spaces.ReplaceAllString(strings.TrimSpace(seg), " ")
		if seg == "" {
			continue
		}
		if !regionSegment.MatchString(seg) {
			return false
		}
	}
	return true
}

// IsUSAlias reports whether text typed into the location box just means "the US".
func IsUSAlias(text string) bool { return usAlias.MatchString(strings.TrimSpace(text)) }

const usToken = `(?:united states|u\.s\.a?\.?|USA|US)`

var inferPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\blocation\s*[:\-–]\s*([^\n.;|]{2,80})`),
	regexp.MustCompile(`(?i)\b(remote\s*[(\-–,:/]\s*` + usToken + `(?:\s*only)?\)?)`),
	regexp.MustCompile(`(?i)\b(` + usToken + `[- ](?:based|only|remote))\b`),
	regexp.MustCompile(`(?i)\b(?:reside|residing|live|living|located|based|authorized to work)\s+(?:in|within)\s+the\s+(` + usToken + `)\b`),
	regexp.MustCompile(`(?i)\b(anywhere in the ` + usToken + `)\b`),
}

// InferUSLocation finds an explicit US-eligibility phrase in a description
// ("Remote (US)", "US-based", "Location: Austin, TX") for boards that have no
// location field. It returns "" when there is no explicit statement, so the
// job is excluded rather than guessed.
func InferUSLocation(text string) string {
	if len(text) > 4000 {
		text = text[:4000]
	}
	for _, re := range inferPatterns {
		if m := re.FindStringSubmatch(text); m != nil && IsUSLocation(m[1]) {
			found := strings.TrimSpace(m[1])
			if len(found) > 80 {
				found = found[:80]
			}
			return found
		}
	}
	return ""
}
