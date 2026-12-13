package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/protometheus/job-board-backend/internal/golden"
)

// goldenCase is one request in a golden scenario.
type goldenCase struct {
	method, path, body string
	headers            map[string]string // nil: same-origin JSON for writes
	name               string
}

// goldenResponse is what a golden file records of a response.
type goldenResponse struct {
	Request     string `json:"request"`
	Status      int    `json:"status"`
	ContentType string `json:"contentType"`
	Body        any    `json:"body,omitempty"`
}

var sameOriginJSON = map[string]string{"Content-Type": "application/json", "Origin": appOrigin}

const goldenResume = "Jane Doe\njane.doe@example.com\n555-010-0100\n\nSummary\nBackend engineer with 6 years of experience building Go services.\n\n" +
	"Experience\nSenior Backend Engineer, Example Corp\n- Built Go and PostgreSQL services on AWS, cutting latency by 40%.\n- Led a team of 4 engineers.\n\n" +
	"Skills\nGo, PostgreSQL, AWS, Docker, Kubernetes, Python\n\nEducation\nB.S. Computer Science\n"

func runGolden(t *testing.T, name string, cases []goldenCase) {
	t.Helper()
	h := goldenServer(t)
	out := make([]goldenResponse, 0, len(cases))
	for _, c := range cases {
		headers := c.headers
		if headers == nil && c.method != "GET" {
			headers = sameOriginJSON
		}
		rec := do(h, c.method, c.path, headers, c.body)
		ct := rec.Header().Get("Content-Type")
		resp := goldenResponse{Request: c.method + " " + c.path, Status: rec.Code, ContentType: ct}
		if c.name != "" {
			resp.Request += " (" + c.name + ")"
		}
		switch {
		case strings.HasPrefix(ct, "application/json"):
			if err := json.Unmarshal(rec.Body.Bytes(), &resp.Body); err != nil {
				t.Fatalf("%s: invalid JSON response: %v", resp.Request, err)
			}
			if c.path == "/api/skills" {
				resp.Body = trimCatalog(resp.Body)
			}
		case rec.Code != http.StatusOK:
			resp.Body = rec.Body.String()
		}
		out = append(out, resp)
	}
	golden.JSON(t, name, out)
}

// trimCatalog keeps the skills catalog golden small: its size and first entries.
func trimCatalog(body any) any {
	m, ok := body.(map[string]any)
	if !ok {
		return body
	}
	skills, _ := m["skills"].([]any)
	m["skillCount"] = len(skills)
	m["skills"] = skills[:min(3, len(skills))]
	return m
}

func TestGoldenStaticRoutes(t *testing.T) {
	runGolden(t, "http_static", []goldenCase{
		{method: "GET", path: "/healthz"},
		{method: "GET", path: "/api/boards"},
		{method: "GET", path: "/api/status"},
		{method: "GET", path: "/status"},
		{method: "GET", path: "/"},
		{method: "GET", path: "/api/titles?q=go&limit=3"},
		{method: "GET", path: "/api/titles"},
		{method: "GET", path: "/api/skills"},
		{method: "POST", path: "/api/cache/clear", body: "{}"},
	})
}

func TestGoldenSearch(t *testing.T) {
	const all = "/api/boards/search?sources=remotive,jobicy,flaky"
	runGolden(t, "http_search", []goldenCase{
		{method: "GET", path: all},
		{method: "GET", path: all + "&page=2"},
		{method: "GET", path: all + "&q=go+engineer"},
		{method: "GET", path: all + "&q=engineer&location=California"},
		{method: "GET", path: all + "&sort=newest"},
		{method: "GET", path: all + "&sort=title"},
		{method: "GET", path: all + "&sort=company"},
		{method: "GET", path: all + "&remote=full&salary=listed"},
		{method: "GET", path: all + "&level=senior&exclude=Globex"},
		{method: "GET", path: all + "&maxAge=3"},
		{method: "GET", path: "/api/boards/search?sources=jobicy&maxAge=any"},
	})
}

func TestGoldenErrorShapes(t *testing.T) {
	foreign := map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}
	runGolden(t, "http_errors", []goldenCase{
		{method: "GET", path: "/api/boards/search", name: "no sources"},
		{method: "GET", path: "/api/boards/search?sources=evil", name: "unknown source"},
		{method: "GET", path: "/api/boards/search?sources=remotive&sort=evil"},
		{method: "GET", path: "/api/boards/search?sources=remotive&page=0"},
		{method: "GET", path: "/api/boards/search?sources=remotive&maxAge=45"},
		{method: "GET", path: "/api/boards/search?sources=remotive&level=wizard"},
		{method: "GET", path: "/api/titles?limit=99"},
		{method: "GET", path: "/api/jobs", name: "unknown route"},
		{method: "GET", path: "/healthz", headers: map[string]string{"Host": "evil.example"}, name: "foreign host"},
		{method: "POST", path: "/api/cache/clear", body: "{}", headers: foreign, name: "foreign origin"},
		{method: "POST", path: "/api/cache/clear", body: "{}", headers: map[string]string{"Content-Type": "application/json"}, name: "no origin"},
		{method: "POST", path: "/api/cache/clear", body: "x", headers: map[string]string{"Content-Type": "text/plain", "Origin": appOrigin}, name: "wrong content type"},
		{method: "POST", path: "/api/cache/clear", body: "{nope", name: "invalid JSON"},
		{method: "GET", path: "/api/resume", name: "none saved"},
		{method: "PUT", path: "/api/resume/target", body: `{"targetRole":"Go Developer"}`, name: "none saved"},
		{method: "PUT", path: "/api/resume/skills", body: `{"add":["Go"]}`, name: "none saved"},
		{method: "DELETE", path: "/api/resume", name: "none saved"},
		{method: "PUT", path: "/api/resume", body: `{"filename":"cv.exe","contentBase64":"aGk="}`, name: "unsupported type"},
		{method: "PUT", path: "/api/resume", body: `{"filename":"cv.txt","contentBase64":"!!"}`, name: "bad base64"},
		{method: "PUT", path: "/api/resume", body: `{"filename":"cv.txt","contentBase64":"aGVsbG8gd29ybGQ="}`, name: "no skills"},
		{method: "POST", path: "/api/resume/review", body: "{nope", name: "invalid JSON"},
		{method: "POST", path: "/api/resume/review", body: `{"text":"x"}`, headers: foreign, name: "foreign origin"},
	})
}

func TestGoldenResumeFlow(t *testing.T) {
	upload := uploadBody("jane-doe.txt", []byte(goldenResume))
	const all = "/api/boards/search?sources=remotive,jobicy"
	runGolden(t, "http_resume", []goldenCase{
		{method: "PUT", path: "/api/resume", body: upload, name: "with target"},
		{method: "GET", path: "/api/resume"},
		{method: "GET", path: all + "&sort=match", name: "scored by the saved resume"},
		{method: "PUT", path: "/api/resume/target", body: `{"targetRole":"Backend Engineer"}`},
		{method: "PUT", path: "/api/resume/target", body: `{"targetRole":""}`, name: "clears the target"},
		{method: "PUT", path: "/api/resume/skills", body: `{"add":["Rust"],"remove":["Python"]}`},
		{method: "PUT", path: "/api/resume/skills", body: `{"add":["Not A Skill"]}`, name: "unknown skill"},
		{method: "POST", path: "/api/resume/review", body: `{"text":` + jsonString(goldenResume) + `,"targetRole":"Backend Engineer"}`},
		{method: "DELETE", path: "/api/resume"},
		{method: "GET", path: "/api/resume", name: "after delete"},
	})
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
