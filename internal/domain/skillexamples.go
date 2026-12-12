package domain

import "strings"

// Example bullets for a skill the resume doesn't show. Each starts with a
// strong verb and keeps [bracketed] gaps for the facts only the user knows.

var skillExamples = map[string]string{
	"Git":        "Used Git to manage branching and code reviews for a team of [N] engineers",
	"Docker":     "Containerized [service] with Docker, cutting setup time for new developers by [N]%",
	"Kubernetes": "Deployed [N] services to Kubernetes, improving uptime to [N]%",
	"AWS":        "Deployed [service] on AWS, reducing infrastructure cost by [N]%",
	"SQL":        "Wrote SQL queries and reports that cut [task] time by [N]%",
	"React":      "Built [N] React features used by [N] users, improving [metric] by [N]%",
	"Python":     "Automated [task] with Python, saving [N] hours per week",
	"CI/CD":      "Set up CI/CD pipelines that cut release time from [N] hours to [N] minutes",
}

var categoryExamples = map[string]string{
	CatLanguage: "Built [feature or service] in %s, improving [metric] by [N]%",
	CatFrontend: "Built [N] user-facing features with %s, improving [metric] by [N]%",
	CatBackend:  "Developed [N] services with %s handling [N] requests per day",
	CatData:     "Used %s to analyze [dataset], delivering insights that [result]",
	CatDatabase: "Designed and tuned %s queries, cutting report time by [N]%",
	CatCloud:    "Deployed [service] with %s, cutting release time by [N]%",
	CatMobile:   "Shipped [N] features in %s used by [N] users",
	CatTesting:  "Wrote automated tests with %s, raising coverage to [N]% and catching regressions before release",
	CatPractice: "Applied %s on a team of [N] engineers, delivering [result]",
	CatSecurity: "Strengthened [system] with %s, closing [N] vulnerabilities",
	CatDesign:   "Designed [N] screens in %s, improving [metric] by [N]%",
}

const genericExample = "Used %s to [task], improving [metric] by [N]%"

// ExampleBullet is a resume bullet, without its marker, that shows the skill
// in use. The user fills in the [bracketed] parts.
func ExampleBullet(skill string) string {
	for name, ex := range skillExamples {
		if strings.EqualFold(name, skill) {
			return ex
		}
	}
	tmpl := genericExample
	if hit, ok := CatalogSkill(skill); ok {
		if t, found := categoryExamples[hit.Category]; found {
			tmpl = t
		}
	}
	return strings.Replace(tmpl, "%s", skill, 1)
}
