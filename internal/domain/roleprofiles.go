package domain

// Role profiles: what postings for each role family commonly require (core)
// and often list (common), as catalog skills. A requirement is met by any one
// of its skills, so "a backend language" is met by Go or Java alike.

// RoleGeneric is the profile for titles that name no family ("Software Engineer").
const RoleGeneric = "Software engineering"

type roleReq struct {
	label string
	anyOf []string
}

type roleProfile struct {
	core, common []roleReq
}

func one(skill string) roleReq { return roleReq{label: skill, anyOf: []string{skill}} }

func anyOf(label string, skills ...string) roleReq { return roleReq{label: label, anyOf: skills} }

var (
	reqBackendLang = anyOf("A backend language", "Go", "Java", "Python", "Node.js", "C#", "Ruby", "Kotlin", "Scala", "Rust", "PHP", "Elixir")
	reqAnyLang     = anyOf("A programming language", "Python", "Java", "JavaScript", "TypeScript", "Go", "C#", "C++", "Ruby", "Rust", "Kotlin")
	reqJS          = anyOf("JavaScript or TypeScript", "JavaScript", "TypeScript")
	reqUIFramework = anyOf("A frontend framework", "React", "Vue", "Angular", "Svelte", "Next.js")
	reqSQLDatabase = anyOf("A SQL database", "PostgreSQL", "MySQL", "SQL")
	reqAPIs        = anyOf("API design", "REST APIs", "GraphQL", "gRPC")
	reqCloud       = anyOf("A cloud platform", "AWS", "GCP", "Azure")
	reqCICD        = anyOf("CI/CD", "CI/CD", "GitHub Actions", "Jenkins")
	reqTestTool    = anyOf("A test framework", "Selenium", "Cypress", "Playwright", "Jest")
)

var roleProfiles = map[string]roleProfile{
	RoleBackend: {
		core:   []roleReq{reqBackendLang, reqSQLDatabase, reqAPIs, reqCloud, one("Docker")},
		common: []roleReq{one("Kubernetes"), one("Microservices"), one("Distributed systems"), one("Redis"), one("Kafka"), reqCICD, one("System design"), one("Observability")},
	},
	RoleFrontend: {
		core:   []roleReq{reqJS, reqUIFramework, one("HTML"), one("CSS")},
		common: []roleReq{one("TypeScript"), one("Next.js"), one("Redux"), one("Tailwind"), one("Jest"), anyOf("End-to-end testing", "Cypress", "Playwright"), one("Webpack"), one("Figma")},
	},
	RoleFull: {
		core: []roleReq{reqJS, reqUIFramework, anyOf("A backend framework", "Node.js", "Express", "Django", "Rails", "Spring", ".NET", "FastAPI", "Flask"),
			reqSQLDatabase, reqAPIs},
		common: []roleReq{one("TypeScript"), reqCloud, one("Docker"), reqCICD, one("GraphQL"), one("Next.js"), one("Redis"), one("Jest")},
	},
	RoleMobile: {
		core:   []roleReq{anyOf("A mobile platform", "iOS", "Android", "React Native", "Flutter"), anyOf("A mobile language", "Swift", "Kotlin", "Dart", "Java", "TypeScript")},
		common: []roleReq{one("SwiftUI"), one("REST APIs"), one("GraphQL"), reqCICD, one("Test automation"), one("Git")},
	},
	RoleData: {
		core:   []roleReq{one("SQL"), one("Python"), anyOf("Data pipelines", "Airflow", "dbt", "ETL", "Spark"), anyOf("A data warehouse", "Snowflake", "BigQuery", "PostgreSQL")},
		common: []roleReq{one("Spark"), one("Kafka"), one("dbt"), reqCloud, one("Docker"), anyOf("A BI tool", "Tableau", "Power BI"), one("Pandas")},
	},
	RoleML: {
		core:   []roleReq{one("Python"), one("Machine learning"), anyOf("An ML framework", "PyTorch", "TensorFlow", "scikit-learn")},
		common: []roleReq{one("Deep learning"), one("LLMs"), one("NLP"), one("Pandas"), one("NumPy"), one("SQL"), one("Spark"), one("Docker"), reqCloud},
	},
	RoleDevOps: {
		core:   []roleReq{reqCloud, one("Kubernetes"), anyOf("Infrastructure as code", "Terraform", "Ansible"), reqCICD, one("Linux")},
		common: []roleReq{one("Docker"), one("Observability"), one("Bash"), anyOf("A scripting language", "Python", "Go"), one("Serverless"), one("GitHub Actions")},
	},
	RoleSecurity: {
		core:   []roleReq{anyOf("Security testing", "Application security", "Penetration testing"), one("IAM"), reqCloud},
		common: []roleReq{one("SIEM"), one("Linux"), one("Python"), one("Bash"), one("Kubernetes"), one("Docker")},
	},
	RoleQA: {
		core:   []roleReq{one("Test automation"), reqTestTool, anyOf("A programming language", "Python", "Java", "JavaScript", "TypeScript")},
		common: []roleReq{reqCICD, one("Agile"), one("REST APIs"), one("Git"), one("Playwright")},
	},
	RoleDesign: {
		core:   []roleReq{one("Figma"), one("UX research")},
		common: []roleReq{one("HTML"), one("CSS"), one("Agile")},
	},
	RoleGeneric: {
		core:   []roleReq{reqAnyLang, one("Git"), reqSQLDatabase},
		common: []roleReq{reqAPIs, reqCICD, one("Docker"), reqCloud, one("System design"), one("Test automation")},
	},
}
