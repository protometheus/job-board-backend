package domain

import (
	"regexp"
	"strings"
)

// Tech-only policy: results are computer/tech roles. A job is kept only if its
// title is a tech role, decided in this order:
//
//  1. Non-computer engineering or technician roles → excluded
//     ("Director of Chemical Engineering", "HVAC Technician"), unless the
//     title is clearly computer work ("Process Automation Software Engineer").
//  2. AI-trainer / annotation gigs → excluded, unless it's a coding role.
//  3. A core tech role (software/data/ML/devops/security/design/…) → kept.
//  4. A non-technical role (sales, recruiting, nursing, claims, …) → excluded.
//  5. A broader tech signal in the title (IT, cloud, a language, …) → kept.
//  6. Otherwise kept only if the board tagged it with a tech *category*.

var engineeringFields = strings.Join([]string{
	"chemical", "mechanical", "civil", "structural", "electrical", "petroleum", "nuclear", "biomedical",
	"process", "manufacturing", "industrial", "environmental", "geotechnical", "mining", "aerospace",
	"automotive", "materials", "hvac", "plumbing", "construction", "piping", "packaging", "mechatronics",
	"metallurgical", "power", "energy", "water", "wastewater", "transportation", "traffic", "highway", "marine",
	"naval", "agricultural", "textile", "welding", "tooling", "facilities", "field service", "maintenance",
	"quality control", "process safety", "clinical", "medical device", "biotech", "pharmaceutical", "drilling",
	"reservoir", "refinery", "plant", "substation", "rf", "antenna", "optical", "acoustic", "thermal",
	"mechanical design", "project", "geological", "petrochemical", "electromechanical", "controls",
	"transmission", "distribution", "utility", "utilities", "underground", "professional",
}, "|")

var (
	// The field may be a few words before the role: "Civil / Structural Forensic Engineer".
	nonComputerEngineering = regexp.MustCompile(`(?i)\b(?:` + engineeringFields +
		`)\b(?:[\s/&,-]+[\w-]+){0,3}?[\s/&,-]+(?:engineers?|engineering|technicians?|technologists?|designers?|drafters?)\b`)
	// Field word right after the role: "Professional Engineer Civil".
	nonComputerEngineeringAfter = regexp.MustCompile(`(?i)\b(?:engineers?|engineering)\b[\s,/–-]+(?:` + engineeringFields + `)\b`)
	computerWord                = regexp.MustCompile(`(?i)\b(?:software|data (?:engineers?|scientists?|analysts?|platform|pipelines?)|ml|ai|cloud|devops|platform|security|firmware|embedded|network|web|mobile|full[- ]?stack|front[- ]?end|back[- ]?end|developers?)\b`)
	nonTechTechnician           = regexp.MustCompile(`(?i)\b(?:pharmacy|surgical|veterinary|vet|lab|laboratory|nail|automotive|hvac|maintenance|medical|radiolog\w*|ultrasound|sterile processing|dental|ophthalmic|psychiatric|ekg|emt|ct|mri|x-ray|quality(?: assurance| control)?|qa|qc|manufacturing|production|assembly)\s+tech(?:nicians?|nologists?)?\b`)

	aiTrainer  = regexp.MustCompile(`(?i)\b(?:ai|ml)\b.*\b(?:trainers?|tutors?|raters?|evaluators?|annotators?|annotation|reviewers?)\b|\b(?:data annotation|annotators?|raters?)\b`)
	codingRole = regexp.MustCompile(`(?i)\b(?:developer|engineer|programmer|coder|software|data scientist)s?\b`)

	coreTech = regexp.MustCompile(`(?i)\b(?:` + strings.Join([]string{
		// Any "engineer" that survived the non-computer check, e.g. "Customer Success Engineer".
		`engineers?`, `software`, `developers?`, `programmers?`, `coders?`, `swe`, `sdet`, `sre`, `site reliability`,
		`devops`, `devsecops`, `mlops`, `dataops`, `full[- ]?stack`, `front[- ]?end`, `back[- ]?end`,
		`web (?:developer|engineer)`, `mobile`, `ios`, `android`, `data (?:engineer|scientist|analyst|architect|platform)`,
		`machine learning`, `ml`, `ai`, `llm`, `nlp`, `computer vision`, `deep learning`, `research (?:engineer|scientist)`,
		`cloud`, `infrastructure`, `platform (?:engineer|architect)`, `security (?:engineer|analyst|architect)`,
		`cyber ?security`, `appsec`, `infosec`, `penetration`, `qa`, `test automation`, `quality assurance`,
		`solutions? (?:engineer|architect)`, `sales engineer`, `forward deployed`, `systems? (?:engineer|administrator|architect)`,
		`network (?:engineer|administrator)`, `database`, `dba`, `embedded`, `firmware`, `fpga`, `asic`, `hardware`,
		`blockchain`, `smart contract`, `solidity`, `game (?:developer|engineer|designer)`,
		`ux`, `ui`, `user experience`, `product designer`, `interaction designer`, `visual designer`, `web designer`,
		`product (?:manager|owner)`, `technical (?:program|project|product) manager`, `engineering manager`,
		`tech(?:nical)? lead`, `cto`, `vp,? (?:of )?engineering`, `head of (?:engineering|data|ai|product)`,
		`director,? (?:of )?(?:engineering|software|data|ai|product)`, `technical writer`, `developer (?:advocate|relations)`,
		`support engineer`, `it (?:support|specialist|administrator|manager)`, `help ?desk`,
	}, "|") + `)\b`)

	nonTechRole = regexp.MustCompile(`(?i)\b(?:recruit(?:er|ing)|talent acquisition|sourcer|account executive|account manager|` +
		`sales (?:rep(?:resentative)?|manager|director|development|associate|specialist)|business development|customer success|` +
		`customer service|marketing|copywriter|construction|surveyor|estimator|content (?:writer|marketing)|nurse|physician|` +
		`therapist|pharmacist|counselor|teacher|tutor|attorney|lawyer|paralegal|accountant|bookkeeper|claims|underwriter|` +
		`loan officer|insurance agent|driver|warehouse|cashier|retail|chef|cook|caregiver|dental|veterinar\w*|liaison|` +
		`executive assistant|office manager|receptionist|hr (?:generalist|manager|business partner)|payroll|` +
		`interior designer|fashion designer)\b`)

	broadTech = regexp.MustCompile(`(?i)\b(?:engineer(?:s|ing)?|architect|technical|technology|it|cloud|aws|azure|gcp|kubernetes|` +
		`python|java|javascript|typescript|golang|rust|ruby|rails|php|laravel|react|vue|angular|node(?:\.js)?|\.net|c\+\+|c#|` +
		`scala|kotlin|swift|django|salesforce|sap|erp|crm|analytics|business intelligence|bi|data|automation|api|integration|` +
		`implementation|crypto|web3|saas|devrel|scrum master|agile coach|designer|design (?:director|lead|manager))\b`)

	// Board *category* tags only (whole tag), not skill tags like "ai" that non-tech jobs also carry.
	techCategoryTag = regexp.MustCompile(`(?i)^(?:programming|software development|development|engineering|devops(?: and sysadmin)?|` +
		`sysadmin|design|ux|ui|data|data science|it|qa|security|laravel|crypto|full[- ]stack|front[- ]end|back[- ]end)$`)
)

// IsTechJob reports whether a job is a computer/tech role.
func IsTechJob(j Job) bool {
	title := j.Title
	nonComputerField := nonComputerEngineering.MatchString(title) || nonComputerEngineeringAfter.MatchString(title)
	if nonComputerField && !computerWord.MatchString(title) {
		return false
	}
	if nonTechTechnician.MatchString(title) {
		return false
	}
	if aiTrainer.MatchString(title) && !codingRole.MatchString(title) {
		return false
	}
	if coreTech.MatchString(title) {
		return true
	}
	if nonTechRole.MatchString(title) {
		return false
	}
	if broadTech.MatchString(title) {
		return true
	}
	for _, tag := range j.Tags {
		if techCategoryTag.MatchString(strings.TrimSpace(tag)) {
			return true
		}
	}
	return false
}
