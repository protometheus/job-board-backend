package domain

import (
	"regexp"
	"strings"
	"unicode"
)

// One review rule is a function from the text to findings. Each rule lives
// here once (CLAUDE.md rule 2); the date rule is in reviewdates.go.
var reviewRules = []func(text string) []finding{
	weakOpenerFindings, wordyFindings, firstPersonFindings, fillerFindings,
	dateFormatFindings, spacingFindings, noNumberFindings,
}

const bulletPrefix = `^[ \t]*(?:(?:[•●▪◦‣∙·*–-]|\d{1,2}[.)])[ \t]+)?`

var (
	weakOpenerRe  = regexp.MustCompile(`(?m)` + bulletPrefix + `((?i:responsible for|helped|worked on|assisted with))\b`)
	wordyRe       = regexp.MustCompile(`(?i)\b(utilized|utilizing|utilize|in order to)\b`)
	firstPersonRe = regexp.MustCompile(`(?m)` + bulletPrefix + `((?:I|My)[ \t]+)\S`)
	fillerRe      = regexp.MustCompile(`(?i)\b(various|successfully)\b[ \t]?`)
	spaceRunRe    = regexp.MustCompile(` {2,}`)
)

var weakOpenerVerbs = map[string]string{
	"responsible for": "Led", "helped": "Supported", "worked on": "Built", "assisted with": "Supported",
}

var wordyTerms = map[string]string{"utilized": "used", "utilizing": "using", "utilize": "use", "in order to": "to"}

func weakOpenerFindings(text string) []finding {
	var out []finding
	for _, m := range weakOpenerRe.FindAllStringSubmatchIndex(text, -1) {
		phrase := text[m[2]:m[3]]
		verb := weakOpenerVerbs[strings.ToLower(phrase)]
		out = append(out, finding{rule: RuleWeakOpener, title: "Start with a strong verb",
			detail: "“" + phrase + "” says little about what you did. Lead with an action verb such as “" + verb + "”.",
			start:  m[2], end: m[3], replacement: replaceWith(verb)})
	}
	return out
}

func wordyFindings(text string) []finding {
	var out []finding
	for _, m := range wordyRe.FindAllStringSubmatchIndex(text, -1) {
		word := text[m[2]:m[3]]
		short := matchCase(word, wordyTerms[strings.ToLower(word)])
		out = append(out, finding{rule: RuleWordy, title: "Use a simpler word",
			detail: "“" + word + "” can be just “" + short + "”.", start: m[2], end: m[3], replacement: replaceWith(short)})
	}
	return out
}

// matchCase gives replacement the capital letter of the word it replaces.
func matchCase(word, replacement string) string {
	if word != "" && unicode.IsUpper([]rune(word)[0]) {
		r := []rune(replacement)
		r[0] = unicode.ToUpper(r[0])
		return string(r)
	}
	return replacement
}

func firstPersonFindings(text string) []finding {
	var out []finding
	for _, m := range firstPersonRe.FindAllStringSubmatchIndex(text, -1) {
		out = append(out, finding{rule: RuleFirstPerson, title: "Drop the first person",
			detail: "Resume bullets leave out “I” and “my”; start with the action.",
			start:  m[2], end: m[3], replacement: replaceWith("")})
	}
	return out
}

func fillerFindings(text string) []finding {
	var out []finding
	for _, m := range fillerRe.FindAllStringSubmatchIndex(text, -1) {
		word := text[m[2]:m[3]]
		out = append(out, finding{rule: RuleFiller, title: "Cut a filler word",
			detail: "“" + word + "” adds length, not information.", start: m[0], end: m[1], replacement: replaceWith("")})
	}
	return out
}

func spacingFindings(text string) []finding {
	var out []finding
	for _, m := range spaceRunRe.FindAllStringIndex(text, -1) {
		if m[0] == 0 || m[1] == len(text) || text[m[0]-1] == '\n' || text[m[1]] == '\n' || text[m[1]] == '\r' {
			continue // indentation and trailing spaces aren't double spaces between words
		}
		out = append(out, finding{rule: RuleSpacing, title: "Fix the spacing",
			detail: "Use a single space between words.", start: m[0], end: m[1], replacement: replaceWith(" ")})
	}
	return out
}

// noNumberFindings flags bullets of at least four words that contain no digit.
func noNumberFindings(text string) []finding {
	var out []finding
	pos := 0
	for _, line := range strings.SplitAfter(text, "\n") {
		start := pos
		pos += len(line)
		body := strings.TrimRightFunc(line, unicode.IsSpace)
		trimmed := strings.TrimLeftFunc(body, unicode.IsSpace)
		if !bulletRe.MatchString(trimmed) || len(strings.Fields(trimmed)) < 5 || strings.ContainsAny(trimmed, "0123456789") {
			continue
		}
		marker := bulletRe.FindString(trimmed)
		s := start + (len(body) - len(trimmed)) + len(marker)
		out = append(out, finding{rule: RuleNoNumbers, title: "Add a number",
			detail: "This bullet has no figure. Add a count, percentage, amount or time saved if you have one.",
			start:  s, end: start + len(body)})
	}
	return out
}

// targetSkillFindings flags, on the Skills heading (or the first line), each
// skill the target role's title or core requirements ask for and the text lacks.
func targetSkillFindings(text, target string) []finding {
	report := AnalyzeTarget(target, InterpretResume(text))
	at := skillsAnchor(text)
	var out []finding
	for _, req := range report.Requirements {
		if req.Met || (req.Kind != ReqTitle && req.Kind != ReqCore) || len(req.Options) == 0 {
			continue
		}
		out = append(out, finding{rule: RuleTargetSkill, title: "Missing for this role: " + req.Label,
			detail: "A " + report.Title + " role asks for this, and the resume doesn't show it. If you have it, list " +
				strings.Join(req.Options, " or ") + ".",
			start: at[0], end: at[1]})
	}
	return out
}

// skillsAnchor is the byte span of the Skills heading line, else of the first
// non-empty line, else the empty span at 0.
func skillsAnchor(text string) [2]int {
	first, pos := [2]int{}, 0
	haveFirst := false
	for _, line := range strings.SplitAfter(text, "\n") {
		body := strings.TrimRightFunc(line, unicode.IsSpace)
		span := [2]int{pos, pos + len(body)}
		pos += len(line)
		if strings.TrimSpace(body) == "" {
			continue
		}
		if name, _, ok := sectionHeadingOf(body); ok && name == "Skills" {
			return span
		}
		if !haveFirst {
			first, haveFirst = span, true
		}
	}
	return first
}
