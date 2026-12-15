package domain

import (
	"regexp"
	"slices"
	"strings"
)

// US-only policy: a result must be open to the United States, as its location
// says or, when the location names no place, as its description says (see
// hasUSClue). Boards describe eligibility as free text ("USA Only", "Canada,
// United States", "Austin, TX", "TX"). "Worldwide"/"Anywhere" alone is not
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
	usCities = regexp.MustCompile(`(?i)\b(san francisco|new york city|nyc|los angeles|seattle|boston|chicago|austin|denver|atlanta|silicon valley|bay area|` +
		`houston|dallas|philadelphia|phoenix|san diego|miami|pittsburgh|minneapolis|nashville|raleigh|salt lake city|` +
		`detroit|baltimore|palo alto|mountain view|menlo park|sunnyvale|brooklyn|manhattan|stateside|conus|lower 48)\b`)
	// A state code standing alone ("TX", "Remote - NY"). Codes that are also
	// country codes (CA, IN, DE, CO, IL, ...) are too ambiguous to count.
	bareStateCode = regexp.MustCompile(`(?:^|[,;/|()]|\s[-–]\s)\s*(AK|CT|DC|FL|HI|IA|KS|MI|NH|NJ|NM|NV|NY|OH|OK|OR|RI|TX|UT|WA|WI|WY|SF)\s*(?:$|[,;/|()]|\s[-–]\s)`)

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
		usStates.MatchString(text) || usStateCodes.MatchString(text) || usCities.MatchString(text) ||
		bareStateCode.MatchString(text)
}

// IsUSJob reports whether a job is US-based. A location that names a place
// decides by itself; only one that names none ("", "Remote", "Anywhere") lets
// the title and description decide.
func IsUSJob(j Job) bool {
	return IsUSLocation(j.Location) || (isPlaceless(j.Location) && hasUSClue(j.Title, j.Description))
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

// Context clues, for a job whose location names no place. Statements about
// where the role or the candidate must be count. A "Headquarters:" line counts
// only beside a supporting US signal (401(k), W-2, US holidays, ...), which
// never counts alone. Pay sentences never count. A job that points somewhere
// else, or says it hires outside the US, is excluded.

// placelessWords are the words a location may hold without naming a place.
var placelessWords = regexp.MustCompile(`(?i)\b(remote|hybrid|on-?site|in[- ]office|anywhere( in the world)?|` +
	`world-?wide|global(ly)?|distributed|flexible|fully|all|first|friendly|only|100%)`)

var nonLetters = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func isPlaceless(location string) bool {
	return nonLetters.ReplaceAllString(placelessWords.ReplaceAllString(location, ""), "") == ""
}

const (
	// "US" is case-sensitive so the pronoun "us" never counts.
	us = `(?:the\s+)?(?:continental\s+|contiguous\s+)?(?:united states|u\.s\.a?\.?|(?-i:\bUSA?\b))`
	// role introduces a statement about this job or its applicants.
	role = `(?:candidates?|applicants?|you|employees?|hires?|(?:this|the)\s+(?:role|position|job))`
)

var usCluePatterns = []*regexp.Regexp{
	// Travel: "travel within the continental US", "CONUS travel".
	regexp.MustCompile(`(?i)\btravel(?:ing)?\b[^.\n]{0,40}(?:\bwithin\s+(?:the\s+)?(?:continental\b|contiguous\b|lower 48|` + us + `)|\bCONUS\b)`),
	// Citizenship, export control and clearances.
	regexp.MustCompile(`(?i)\b(?:U\.S\.|US)\s+(?:citizen(?:s|ship)?|persons?)\s+(?:(?:is\s+|are\s+)?required|only)\b`),
	regexp.MustCompile(`(?i)\b(?:must|requires? (?:you|candidates|applicants) to) be (?:a )?(?:U\.S\.|US|United States) (?:citizen|person)s?\b`),
	regexp.MustCompile(`(?i)\b(?:TS/SCI|ITAR)\b[^\n]{0,80}\b(?:required|US persons?|U\.S\. persons?|citizen)`),
	// Work authorization.
	regexp.MustCompile(`(?i)\b(?:authori[sz]ed|authori[sz]ation|eligible|eligibility|right)\s+to\s+work\s+(?:lawfully\s+)?(?:in|within)\s+` + us),
	regexp.MustCompile(`(?i)\b(?:(?:U\.S\.|US) work authori[sz]ation|work authori[sz]ation in ` + us + `)`),
	// Where the role or candidate must be.
	regexp.MustCompile(`(?i)\b` + role + `\b[^.\n]{0,60}\b(?:reside|live|be located|be based|based|located|sit)\s+(?:anywhere\s+)?(?:in|within)\s+` + us),
	regexp.MustCompile(`(?i)\bmust (?:reside|live|be located|be based) (?:in|within) ` + us),
	regexp.MustCompile(`(?i)\b` + role + `\s+(?:is|are|must be|should be)\s+(?:a\s+)?(?:fully\s+)?(?:remote\s+(?:and\s+)?)?(?:U\.S\.|US|USA)(?:[- ]based\b|\s*[-–]\s*remote)`),
	regexp.MustCompile(`(?i)\b(?:remote|work(?:ing)?|hire|hiring)\b[^.\n]{0,30}\b(?:anywhere in|within) ` + us),
	regexp.MustCompile(`(?i)\bremote\s*[(\-–,:]\s*` + us),
}

var (
	// A US mention in a short phrase; "us" (the pronoun) never counts.
	usNamed      = regexp.MustCompile(`\b(US|USA)\b|U\.S\.|(?i:\bunited states\b)`)
	foreignPlace = regexp.MustCompile(`(?i)\b(canada|toronto|vancouver|montreal|mexico|brazil|latam|latin america|argentina|` +
		`colombia|europe|emea|apac|united kingdom|london|ireland|dublin|germany|berlin|munich|france|paris|spain|portugal|` +
		`netherlands|amsterdam|poland|romania|ukraine|switzerland|zurich|sweden|norway|denmark|finland|italy|austria|belgium|` +
		`greece|turkey|türkiye|israel|india|bangalore|bengaluru|pakistan|philippines|japan|tokyo|osaka|china|singapore|` +
		`hong kong|korea|vietnam|indonesia|malaysia|australia|sydney|new zealand|africa|nigeria|egypt|dubai|asia|oceania|` +
		`kuala lumpur|costa rica|chile|peru|uruguay|estonia|lithuania|czechia|bulgaria|serbia|hungary|lisbon|madrid|barcelona|` +
		`stockholm|manchester|waterloo|ontario|british columbia)\b|\b(UK|EU)\b`)
	locationLine     = regexp.MustCompile(`(?i)\blocation\s*:\s*([^\n.;|]{2,80})`)
	foreignCondition = regexp.MustCompile(`(?i)\b(?:reside|residing|live|living|based|located|authori[sz]ed to work|right to work|eligible to work)\s+(?:in|within)\s+([^.\n;]{2,60})`)
	// boilerplate marks sentences that say nothing about where the job is.
	paySentence      = regexp.MustCompile(`(?i)\b(salary|compensat\w*|pay (?:range|rate|band|scale)|base pay|wage)|[$€£]\s?\d`)
	privacySentence  = regexp.MustCompile(`(?i)\b(privacy|personal (?:data|information))\b`)
	headquarters     = regexp.MustCompile(`(?im)^\s*headquarters\s*:(.*)$`)
	supportingSignal = regexp.MustCompile(`(?i)\b401\s?\(?k\b|\bW-?2\b|\bE-Verify\b|\b(?:US|U\.S\.)[- ](?:based (?:employees|team)|employees|holidays|benefits)\b|` +
		`\b(?:Eastern|Pacific|Central|Mountain)(?: (?:or|and) \w+)? time\b|(?-i:\b(?:EST|PST|EDT|PDT)\b)`)
	hiresAbroad = regexp.MustCompile(`(?i)\b(?:applicants?|candidates?)(?: (?:who are )?(?:based|located|living|residing))? outside (?:of )?(?:the )?(?:US\b|USA\b|U\.S\.|United States)|` +
		`\b(?:hir(?:e|ing)|open to (?:candidates|applicants))\b[^.\n]{0,30}\b(?:outside (?:of )?the (?:US\b|U\.S\.|United States)|anywhere in the world|worldwide|globally)|` +
		`\bwork(?:ing)? remotely (?:in|from) any country\b`)
	refusal  = regexp.MustCompile(`(?i)\b(not|cannot|can't|unable|won't)\b`)
	negation = regexp.MustCompile(`(?i)\b(not (?:be )?(?:required|necessary)|no need|(?:don't|do not|doesn't|does not) (?:need|have) to|outside)\b`)
)

// hasUSClue reports whether a job's title or description says it is US-based.
func hasUSClue(title, description string) bool {
	headline, _, _ := strings.Cut(description, "\n")
	text := headquarters.ReplaceAllString(description, "")
	if foreignOnly(title) || foreignOnly(truncateBytes(headline, 300)) || pointsAbroad(text) ||
		says(description, hiresAbroad, refusal) {
		return false
	}
	if usNamed.MatchString(title) {
		return true
	}
	if hq := headquarters.FindStringSubmatch(description); hq != nil && IsUSLocation(hq[1]) &&
		supportingSignal.MatchString(text) {
		return true
	}
	for _, m := range locationLine.FindAllStringSubmatch(text, -1) {
		if IsUSLocation(m[1]) {
			return true
		}
	}
	for _, re := range usCluePatterns {
		if says(text, re, negation, paySentence) {
			return true
		}
	}
	return false
}

// says reports whether re matches in a sentence that none of unless matches.
func says(text string, re *regexp.Regexp, unless ...*regexp.Regexp) bool {
	for _, at := range re.FindAllStringIndex(text, -1) {
		sentence := sentenceAround(text, at[0], at[1])
		if !slices.ContainsFunc(unless, func(u *regexp.Regexp) bool { return u.MatchString(sentence) }) {
			return true
		}
	}
	return false
}

// pointsAbroad finds a "Location:" line or residency condition naming only
// places outside the US.
func pointsAbroad(description string) bool {
	for _, re := range []*regexp.Regexp{locationLine, foreignCondition} {
		for _, m := range re.FindAllStringSubmatchIndex(description, -1) {
			if foreignOnly(description[m[2]:m[3]]) && !privacySentence.MatchString(sentenceAround(description, m[0], m[1])) {
				return true
			}
		}
	}
	return false
}

// foreignOnly reports whether text names a place outside the US and not the US.
func foreignOnly(text string) bool {
	return foreignPlace.MatchString(text) && !usNamed.MatchString(text) && !IsUSLocation(text)
}

// sentenceEnd ends a sentence or line; "$1.5" and "U.S.-based" don't.
var sentenceEnd = regexp.MustCompile(`\n|[.!?](?:\s|$)`)

// sentenceAround widens a match to its sentence, at most 200 bytes each way.
func sentenceAround(text string, from, to int) string {
	start, end := max(0, from-200), min(len(text), to+200)
	if ends := sentenceEnd.FindAllStringIndex(text[start:from], -1); ends != nil {
		start += ends[len(ends)-1][1]
	}
	if next := sentenceEnd.FindStringIndex(text[to:end]); next != nil {
		end = to + next[0]
	}
	return text[start:end]
}

func truncateBytes(s string, n int) string { return s[:min(len(s), n)] }
