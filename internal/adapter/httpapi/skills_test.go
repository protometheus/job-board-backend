package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSkillCatalogAndEdits(t *testing.T) {
	f := &fakeResumes{}
	srv := NewHandler(Deps{Search: &fakeSearch{}, Resumes: f, AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin}})
	rec := do(srv, "GET", "/api/skills", nil, "")
	var catalog struct {
		Skills []skillDTO `json:"skills"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &catalog) != nil || len(catalog.Skills) < 50 {
		t.Fatalf("catalog: %d %.100s", rec.Code, rec.Body.String())
	}

	same := map[string]string{"Content-Type": "application/json", "Origin": appOrigin}
	edit := func(body string, headers map[string]string) (int, string) {
		rec := do(srv, "PUT", "/api/resume/skills", headers, body)
		return rec.Code, rec.Body.String()
	}
	if code, _ := edit(`{"add":["Go"]}`, same); code != 404 {
		t.Fatalf("no resume: %d", code)
	}
	newResumeServer(f)("PUT", uploadBody("cv.txt", []byte("Go!")), nil)
	code, resp := edit(`{"add":["kubernetes"],"remove":["Go"]}`, same)
	if code != 200 || !strings.Contains(resp, `"name":"Kubernetes"`) || strings.Contains(resp, `"name":"Go"`) {
		t.Fatalf("edit: %d %s", code, resp)
	}
	tooMany := `{"add":[` + strings.TrimSuffix(strings.Repeat(`"Go",`, 51), ",") + `]}`
	for _, c := range []struct {
		body    string
		headers map[string]string
		want    int
	}{
		{`{"add":["Juggling"]}`, same, 400},
		{`{"remove":["Kubernetes"]}`, same, 400}, // the last skill
		{tooMany, same, 400},
		{`nope`, same, 400},
		{`{"add":["Go"]}`, map[string]string{"Content-Type": "application/json", "Origin": "http://evil.example"}, 403},
		{`{"add":["Go"]}`, map[string]string{"Content-Type": "text/plain", "Origin": appOrigin}, 415},
	} {
		if code, _ := edit(c.body, c.headers); code != c.want {
			t.Errorf("%.30s: %d, want %d", c.body, code, c.want)
		}
	}
}

func TestSearchFilterParams(t *testing.T) {
	fs := &fakeSearch{}
	srv := NewHandler(Deps{Search: fs, AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin}})
	base := "/api/boards/search?sources=remotive"
	rec := do(srv, "GET", base+"&remote=full&salary=listed&level=senior,staff&exclude=Acme,%20Globex%20", nil, "")
	if rec.Code != 200 || len(fs.calls) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	p := fs.calls[0]
	if !p.FullyRemote || !p.SalaryListed || strings.Join(p.Levels, ",") != "senior,staff" || strings.Join(p.ExcludeCompanies, "|") != "Acme|Globex" {
		t.Errorf("params %+v", p)
	}
	for _, q := range []string{"&remote=yes", "&salary=high", "&level=ceo", "&exclude=" + strings.Repeat("x,", 21) + "x",
		"&exclude=" + strings.Repeat("y", 81), "&remote=full&remote=any"} {
		if rec := do(srv, "GET", base+q, nil, ""); rec.Code != 400 {
			t.Errorf("%.40s: %d, want 400", q, rec.Code)
		}
	}
}
