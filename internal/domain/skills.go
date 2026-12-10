package domain

// Skill catalog: the one list used to read both resumes and job postings, so a
// skill found in a resume and in a job always has the same canonical name.
//
// Aliases match as whole words, case-insensitively, except those written with
// a leading "=" which must match exactly as written ("=React" skips "react
// quickly"). Words too ambiguous to match safely (C, R, Go alone) are left out
// or handled by a context rule in skillmatch.go.

// Skill categories, in display order.
const (
	CatLanguage = "Languages"
	CatFrontend = "Frontend"
	CatBackend  = "Backend"
	CatData     = "Data & ML"
	CatDatabase = "Databases"
	CatCloud    = "Cloud & DevOps"
	CatMobile   = "Mobile"
	CatTesting  = "Testing"
	CatPractice = "Practices"
	CatSecurity = "Security"
	CatDesign   = "Design"
)

const goAliasExact = "=Go" // matched only in a programming context; see goContext

// SkillCategories lists the categories in display order.
var SkillCategories = []string{CatLanguage, CatFrontend, CatBackend, CatData, CatDatabase, CatCloud,
	CatMobile, CatTesting, CatPractice, CatSecurity, CatDesign}

type skillDef struct {
	name     string
	category string
	aliases  []string
}

var skillCatalog = []skillDef{
	{"Python", CatLanguage, []string{"python"}},
	{"Java", CatLanguage, []string{"java"}},
	{"JavaScript", CatLanguage, []string{"javascript", "ecmascript", "es6"}},
	{"TypeScript", CatLanguage, []string{"typescript"}},
	{"Go", CatLanguage, []string{"golang", goAliasExact}},
	{"Rust", CatLanguage, []string{"=Rust", "rustlang"}},
	{"C++", CatLanguage, []string{"c++", "cpp"}},
	{"C#", CatLanguage, []string{"c#", "csharp"}},
	{"Ruby", CatLanguage, []string{"ruby"}},
	{"PHP", CatLanguage, []string{"php"}},
	{"Kotlin", CatLanguage, []string{"kotlin"}},
	{"Swift", CatLanguage, []string{"=Swift"}},
	{"Scala", CatLanguage, []string{"scala"}},
	{"Elixir", CatLanguage, []string{"elixir"}},
	{"Haskell", CatLanguage, []string{"haskell"}},
	{"Clojure", CatLanguage, []string{"clojure"}},
	{"Dart", CatLanguage, []string{"=Dart"}},
	{"SQL", CatLanguage, []string{"sql", "t-sql", "pl/sql"}},
	{"Bash", CatLanguage, []string{"bash", "shell scripting", "shell scripts"}},

	{"React", CatFrontend, []string{"=React", "react.js", "reactjs"}},
	{"Angular", CatFrontend, []string{"angular", "angularjs"}},
	{"Vue", CatFrontend, []string{"vue", "vue.js", "vuejs"}},
	{"Svelte", CatFrontend, []string{"svelte", "sveltekit"}},
	{"Next.js", CatFrontend, []string{"next.js", "nextjs"}},
	{"Redux", CatFrontend, []string{"redux"}},
	{"HTML", CatFrontend, []string{"html", "html5"}},
	{"CSS", CatFrontend, []string{"css", "css3", "sass", "scss"}},
	{"Tailwind", CatFrontend, []string{"tailwind", "tailwindcss"}},
	{"Webpack", CatFrontend, []string{"webpack"}},

	{"Node.js", CatBackend, []string{"node.js", "nodejs", "node js"}},
	{"Express", CatBackend, []string{"express.js", "expressjs"}},
	{"Django", CatBackend, []string{"django"}},
	{"Flask", CatBackend, []string{"flask"}},
	{"FastAPI", CatBackend, []string{"fastapi"}},
	{"Spring", CatBackend, []string{"spring boot", "spring framework", "springboot", "spring mvc"}},
	{"Rails", CatBackend, []string{"ruby on rails", "=Rails"}},
	{".NET", CatBackend, []string{".net", "asp.net", "dotnet", ".net core"}},
	{"GraphQL", CatBackend, []string{"graphql"}},
	{"REST APIs", CatBackend, []string{"rest api", "rest apis", "restful", "=REST"}},
	{"gRPC", CatBackend, []string{"grpc"}},
	{"Microservices", CatBackend, []string{"microservices", "microservice", "micro-services"}},
	{"Distributed systems", CatBackend, []string{"distributed systems", "distributed system"}},
	{"Kafka", CatBackend, []string{"kafka"}},
	{"RabbitMQ", CatBackend, []string{"rabbitmq"}},

	{"Machine learning", CatData, []string{"machine learning", "=ML"}},
	{"Deep learning", CatData, []string{"deep learning", "neural networks", "neural network"}},
	{"NLP", CatData, []string{"nlp", "natural language processing"}},
	{"LLMs", CatData, []string{"llm", "llms", "large language models", "large language model", "generative ai", "genai"}},
	{"Computer vision", CatData, []string{"computer vision"}},
	{"PyTorch", CatData, []string{"pytorch"}},
	{"TensorFlow", CatData, []string{"tensorflow", "keras"}},
	{"scikit-learn", CatData, []string{"scikit-learn", "sklearn", "scikit learn"}},
	{"Pandas", CatData, []string{"pandas"}},
	{"NumPy", CatData, []string{"numpy"}},
	{"Spark", CatData, []string{"=Spark", "apache spark", "pyspark"}},
	{"Airflow", CatData, []string{"airflow"}},
	{"dbt", CatData, []string{"dbt"}},
	{"ETL", CatData, []string{"etl", "elt", "data pipelines", "data pipeline"}},
	{"Tableau", CatData, []string{"tableau"}},
	{"Power BI", CatData, []string{"power bi", "powerbi"}},

	{"PostgreSQL", CatDatabase, []string{"postgresql", "postgres"}},
	{"MySQL", CatDatabase, []string{"mysql", "mariadb"}},
	{"MongoDB", CatDatabase, []string{"mongodb", "mongo"}},
	{"Redis", CatDatabase, []string{"redis"}},
	{"Elasticsearch", CatDatabase, []string{"elasticsearch", "opensearch"}},
	{"DynamoDB", CatDatabase, []string{"dynamodb"}},
	{"Snowflake", CatDatabase, []string{"=Snowflake"}},
	{"BigQuery", CatDatabase, []string{"bigquery"}},
	{"Cassandra", CatDatabase, []string{"cassandra"}},

	{"AWS", CatCloud, []string{"aws", "amazon web services"}},
	{"GCP", CatCloud, []string{"gcp", "google cloud"}},
	{"Azure", CatCloud, []string{"azure"}},
	{"Kubernetes", CatCloud, []string{"kubernetes", "k8s", "eks", "gke", "aks"}},
	{"Docker", CatCloud, []string{"docker", "containers", "containerization"}},
	{"Terraform", CatCloud, []string{"terraform"}},
	{"Ansible", CatCloud, []string{"ansible"}},
	{"CI/CD", CatCloud, []string{"ci/cd", "ci-cd", "continuous integration", "continuous delivery", "continuous deployment"}},
	{"Jenkins", CatCloud, []string{"jenkins"}},
	{"GitHub Actions", CatCloud, []string{"github actions"}},
	{"Linux", CatCloud, []string{"linux", "unix"}},
	{"Serverless", CatCloud, []string{"serverless", "aws lambda"}},
	{"Observability", CatCloud, []string{"observability", "prometheus", "grafana", "datadog"}},

	{"iOS", CatMobile, []string{"ios"}},
	{"Android", CatMobile, []string{"android"}},
	{"React Native", CatMobile, []string{"react native"}},
	{"Flutter", CatMobile, []string{"flutter"}},
	{"SwiftUI", CatMobile, []string{"swiftui"}},

	{"Test automation", CatTesting, []string{"test automation", "automated testing", "unit testing", "unit tests", "tdd"}},
	{"Jest", CatTesting, []string{"=Jest"}},
	{"Cypress", CatTesting, []string{"cypress"}},
	{"Selenium", CatTesting, []string{"selenium"}},
	{"Playwright", CatTesting, []string{"=Playwright"}},

	{"Agile", CatPractice, []string{"agile", "scrum", "kanban"}},
	{"Git", CatPractice, []string{"git", "github", "gitlab"}},
	{"System design", CatPractice, []string{"system design", "software architecture", "systems architecture"}},

	{"Application security", CatSecurity, []string{"appsec", "application security", "owasp", "secure coding"}},
	{"Penetration testing", CatSecurity, []string{"penetration testing", "pen testing", "pentesting"}},
	{"IAM", CatSecurity, []string{"=IAM", "identity and access management", "oauth", "sso"}},
	{"SIEM", CatSecurity, []string{"siem", "splunk"}},

	{"Figma", CatDesign, []string{"figma"}},
	{"UX research", CatDesign, []string{"ux research", "user research", "usability testing"}},
}

// Related skills policy: which skills count for one another when matching a
// resume to a job (see match.go). Both lists name catalog skills only, and are
// kept short and conservative: a pair belongs here only when a hiring manager
// would usually accept one for the other.
//
//   - Substitute groups: interchangeable tools of one kind. A job skill the
//     resume lacks earns substituteCredit of its weight when the resume lists
//     another skill of its group. It stays in the match's missing list and is
//     also reported as related ("MySQL via PostgreSQL").
//   - Implied skills: using the key skill means using the implied ones too
//     (Next.js is React; Django is Python). The implied skill counts as the
//     resume's own, with the key skill's strength, and is matched. One step
//     only: implications don't chain.

var substituteGroups = [][]string{
	{"PostgreSQL", "MySQL"}, // MariaDB is a MySQL alias in the catalog
	{"AWS", "GCP", "Azure"},
	{"React", "Vue", "Angular", "Svelte"},
	{"Jenkins", "GitHub Actions"},
	{"Kafka", "RabbitMQ"},
	{"Snowflake", "BigQuery"},
	{"Tableau", "Power BI"},
	{"PyTorch", "TensorFlow"},
	{"Cypress", "Selenium", "Playwright"},
}

var impliedSkills = map[string][]string{
	"Next.js":    {"React"},
	"TypeScript": {"JavaScript"},
	"Express":    {"Node.js"},
	"Django":     {"Python"},
	"Flask":      {"Python"},
	"FastAPI":    {"Python"},
	"Spring":     {"Java"},
	"Rails":      {"Ruby"},
	"SwiftUI":    {"Swift"},
}

// substitutesOf lists the other skills in name's substitute group, in group order.
func substitutesOf(name string) []string {
	for _, g := range substituteGroups {
		for _, n := range g {
			if n != name {
				continue
			}
			var out []string
			for _, o := range g {
				if o != name {
					out = append(out, o)
				}
			}
			return out
		}
	}
	return nil
}
