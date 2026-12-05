package domain

import (
	"fmt"
	"strings"
)

// What to add or change for a target role, most important first. Advice
// always says to add only what the candidate has actually done.

func suggestions(r TargetReport, p ResumeProfile) []TargetSuggestion {
	var out []TargetSuggestion
	var commons []string
	roleName := strings.Join(r.Roles, " / ")
	for _, req := range r.Requirements {
		if req.Met {
			continue
		}
		switch req.Kind {
		case ReqTitle:
			out = append(out, TargetSuggestion{PriorityHigh, "Add " + req.Label,
				fmt.Sprintf("The job title names %s, and ATS searches match that exact word. If you've used it, list it under Skills and mention it in a bullet about where you used it.", req.Label)})
		case ReqCore:
			detail := fmt.Sprintf("Most %s postings require this. If you have it, name it explicitly", roleName)
			if len(req.Options) > 1 {
				detail += ", e.g. " + orList(req.Options)
			}
			out = append(out, TargetSuggestion{PriorityHigh, "Add " + lowerFirst(req.Label), detail + "."})
		case ReqSeniority:
			out = append(out, seniorityAdvice(r.Seniority, p))
		case ReqWording:
			out = append(out, TargetSuggestion{PriorityMedium, "Use the job title's wording",
				fmt.Sprintf("Your resume never names the role. Put “%s” (or the closest title you've held) in your headline or summary: recruiters search by title.", r.Title)})
		case ReqCommon:
			commons = append(commons, req.Label)
		}
	}
	if r.Seniority != "" && seniorityRank[p.Seniority] > seniorityRank[r.Seniority]+1 {
		out = append(out, TargetSuggestion{PriorityLow, "Your resume reads as more senior than this role",
			"That's fine, but some screens filter out overqualified candidates. Lead with the hands-on work this role involves."})
	}
	if len(commons) > 0 {
		out = append(out, TargetSuggestion{PriorityLow, "Consider adding nice-to-haves",
			fmt.Sprintf("Often listed for %s roles: %s. Add only the ones you've genuinely used.", roleName, strings.Join(commons, ", "))})
	}
	if len(out) == 0 {
		out = append(out, TargetSuggestion{PriorityLow, "Strong match",
			"Your resume covers this role's requirements. Tailor the summary to each posting's own wording before applying."})
	}
	return out
}

func seniorityAdvice(level string, p ResumeProfile) TargetSuggestion {
	years := fmt.Sprintf("Your resume shows %d years.", p.YearsExperience)
	if p.YearsExperience == 0 {
		years = "Your resume doesn't state your years of experience: add them to your summary (e.g. “7 years building …”)."
	}
	return TargetSuggestion{PriorityMedium, "Show " + strings.TrimSuffix(level, "+") + "-level experience",
		fmt.Sprintf("%s roles usually ask for %d+ years. %s Highlight scope: projects you led, people you mentored, systems you owned.",
			level, seniorityYears[level], years)}
}

func orList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

// lowerFirst lowercases a leading article ("A SQL database" → "a SQL
// database") so it reads mid-sentence; skill names keep their case.
func lowerFirst(s string) string {
	for _, art := range []string{"A ", "An "} {
		if strings.HasPrefix(s, art) {
			return strings.ToLower(art[:1]) + s[1:]
		}
	}
	return s
}
