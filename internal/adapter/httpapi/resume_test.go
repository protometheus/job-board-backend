package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

type fakeResumes struct {
	saved     *usecase.StoredResume
	gotName   string
	gotBytes  []byte
	gotTarget string
	err       error
}

func (f *fakeResumes) Upload(_ context.Context, name string, content []byte, target string) (usecase.StoredResume, domain.ATSView, error) {
	f.gotName, f.gotBytes, f.gotTarget = name, content, target
	if f.err != nil {
		return usecase.StoredResume{}, domain.ATSView{}, f.err
	}
	r := usecase.StoredResume{Filename: name, UploadedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
		InterpreterVersion: domain.InterpreterVersion,
		Profile: domain.ResumeProfile{Skills: []domain.SkillHit{{Name: "Go", Category: domain.CatLanguage, Mentions: 2}},
			ATS: domain.ATSReport{Score: 80, Format: "txt",
				Checks:   []domain.ATSCheck{{ID: "email", Title: "Email address", Status: domain.ATSPass, Detail: "Found."}},
				Sections: []domain.ATSSection{{Name: "Skills", Found: true}},
				Contact:  []domain.ATSField{{Label: "Email", Found: true}, {Label: "Phone", Found: false}},
				Stats:    domain.ATSStats{Words: 3}}}}
	f.saved = &r
	return r, domain.ATSView{Text: "Go!\nsam@example.com", Contact: map[string]string{"Email": "sam@example.com"}}, nil
}

func (f *fakeResumes) Get(context.Context) (usecase.StoredResume, bool, error) {
	if f.saved == nil {
		return usecase.StoredResume{}, false, nil
	}
	return *f.saved, true, nil
}

func (f *fakeResumes) Retarget(_ context.Context, title string) (usecase.StoredResume, bool, error) {
	f.gotTarget = title
	if f.saved == nil {
		return usecase.StoredResume{}, false, nil
	}
	f.saved.Profile.Target = nil
	if title != "" {
		f.saved.Profile.Target = &domain.TargetReport{Title: title}
	}
	return *f.saved, true, nil
}

func (f *fakeResumes) EditSkills(_ context.Context, add, remove []string) (usecase.StoredResume, bool, error) {
	if f.saved == nil {
		return usecase.StoredResume{}, false, nil
	}
	p, bad, ok := f.saved.Profile.EditSkills(add, remove)
	if !ok && bad == "" {
		return usecase.StoredResume{}, true, usecase.ErrNoSkillsLeft
	}
	if !ok {
		return usecase.StoredResume{}, true, fmt.Errorf("%q: %w", bad, usecase.ErrUnknownSkill)
	}
	f.saved.Profile = p
	return *f.saved, true, nil
}

func (f *fakeResumes) Delete(context.Context) (bool, error) {
	was := f.saved != nil
	f.saved = nil
	return was, nil
}

// resumeCall sends a request to /api/resume; nil headers mean same-origin JSON.
type resumeCall func(method, body string, headers map[string]string) (int, string)

func newResumeServer(f *fakeResumes) resumeCall {
	srv := NewHandler(Deps{Search: &fakeSearch{}, Resumes: f, AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin}})
	return func(method, body string, headers map[string]string) (int, string) {
		if headers == nil {
			headers = map[string]string{"Content-Type": "application/json", "Origin": appOrigin}
		}
		rec := do(srv, method, "/api/resume", headers, body)
		return rec.Code, rec.Body.String()
	}
}

func uploadBody(name string, content []byte) string {
	b, _ := json.Marshal(map[string]string{"filename": name, "contentBase64": base64.StdEncoding.EncodeToString(content)})
	return string(b)
}

func TestResumeLifecycle(t *testing.T) {
	f := &fakeResumes{}
	call := newResumeServer(f)

	if code, _ := call("GET", "", map[string]string{}); code != 404 {
		t.Fatalf("GET before upload: %d", code)
	}
	code, body := call("PUT", uploadBody(`C:\fakepath\cv.docx`, []byte("Go!")), nil)
	if code != 200 || f.gotName != "cv.docx" || string(f.gotBytes) != "Go!" {
		t.Fatalf("PUT: %d %s (name %q)", code, body, f.gotName)
	}
	var dto resumeDTO
	if err := json.Unmarshal([]byte(body), &dto); err != nil {
		t.Fatal(err)
	}
	if dto.Filename != "cv.docx" || dto.Stale || len(dto.Skills) != 1 || dto.Skills[0].Name != "Go" ||
		dto.Roles == nil || len(dto.Categories) == 0 || dto.UploadedAt != "2026-12-04T00:00:00.000Z" {
		t.Fatalf("dto = %+v", dto)
	}
	if code, body := call("GET", "", map[string]string{}); code != 200 || !strings.Contains(body, `"cv.docx"`) {
		t.Fatalf("GET: %d %s", code, body)
	}
	if code, body := call("DELETE", "{}", nil); code != 200 || body != `{"deleted":true}`+"\n" {
		t.Fatalf("DELETE: %d %q", code, body)
	}
}

func TestResumeUploadValidation(t *testing.T) {
	jsonHdr := map[string]string{"Content-Type": "application/json", "Origin": appOrigin}
	big := strings.Repeat("A", maxResumeBodyBytes+1)
	cases := []struct {
		name    string
		method  string
		body    string
		headers map[string]string
		want    int
	}{
		{"no origin", "PUT", uploadBody("cv.txt", []byte("Go")), map[string]string{"Content-Type": "application/json"}, 403},
		{"foreign origin", "PUT", uploadBody("cv.txt", []byte("Go")), map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}, 403},
		{"not json", "PUT", "filename=cv.txt", map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": appOrigin}, 415},
		{"too large", "PUT", `{"filename":"cv.txt","contentBase64":"` + big + `"}`, jsonHdr, 413},
		{"invalid json", "PUT", "{", jsonHdr, 400},
		{"no filename", "PUT", uploadBody("  ", []byte("Go")), jsonHdr, 400},
		{"long filename", "PUT", uploadBody(strings.Repeat("a", 201)+".txt", []byte("Go")), jsonHdr, 400},
		{"bad base64", "PUT", `{"filename":"cv.txt","contentBase64":"%%%"}`, jsonHdr, 400},
		{"delete without json", "DELETE", "", map[string]string{"Origin": appOrigin}, 415},
		{"delete without origin", "DELETE", "{}", map[string]string{"Content-Type": "application/json"}, 403},
	}
	for _, c := range cases {
		if code, body := newResumeServer(&fakeResumes{})(c.method, c.body, c.headers); code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, code, body, c.want)
		}
	}
}

func TestResumeUploadErrors(t *testing.T) {
	cases := []struct {
		err  error
		want int
		msg  string
	}{
		{fmt.Errorf("ext: %w", usecase.ErrUnsupportedResume), 415, "Upload a .pdf, .docx, .txt or .md file"},
		{fmt.Errorf("zip: secret detail: %w", usecase.ErrUnreadableResume), 422, "The resume file could not be read"},
		{usecase.ErrNoSkillsFound, 422, "No skills were recognized in this resume"},
		{fmt.Errorf("11 MB: %w", usecase.ErrResumeTooLarge), 413, "Resume files can be at most 10 MB"},
		{fmt.Errorf("disk full at /secret/path"), 500, "Internal server error"},
	}
	for _, c := range cases {
		code, body := newResumeServer(&fakeResumes{err: c.err})("PUT", uploadBody("cv.txt", []byte("Go")), nil)
		if code != c.want || !strings.Contains(body, c.msg) || strings.Contains(body, "secret") {
			t.Errorf("%v: %d %s", c.err, code, body)
		}
	}
}

func TestResumeRoutesAbsentWithoutManager(t *testing.T) {
	if rec := do(newServer(&fakeSearch{}), "GET", "/api/resume", nil, ""); rec.Code != 404 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestSearchPresentsMatch(t *testing.T) {
	job := domain.RankedJob{Job: domain.Job{ID: "a:1"}, Match: &domain.Match{Score: 72, Matched: []string{"Go"},
		Required: []string{"Go"}, Level: domain.LevelAbove, YearsRequired: 5,
		Related: []domain.RelatedSkill{{Skill: "MySQL", Via: "PostgreSQL"}}}}
	dto := presentJob(job)
	if dto.Match == nil || dto.Match.Score != 72 || dto.Match.Missing == nil {
		t.Fatalf("match = %+v", dto.Match)
	}
	b, _ := json.Marshal(dto.Match)
	if want := `"required":["Go"],"preferred":[],"level":"above","yearsRequired":5,"related":[{"skill":"MySQL","via":"PostgreSQL"}]`; !strings.Contains(string(b), want) {
		t.Fatalf("match JSON %s, want %s", b, want)
	}
	b, _ = json.Marshal(presentJob(domain.RankedJob{Job: domain.Job{ID: "a:2"}}))
	if !strings.Contains(string(b), `"match":null`) {
		t.Fatalf("no-match job: %s", b)
	}
}

func TestResumeBodyLimitFitsTheLargestFile(t *testing.T) {
	encoded := base64.StdEncoding.EncodedLen(usecase.MaxResumeBytes)
	if encoded+maxFilenameRunes*4+100 > maxResumeBodyBytes {
		t.Fatalf("a %d-byte file encodes to %d bytes, over the %d-byte body limit", usecase.MaxResumeBytes, encoded, maxResumeBodyBytes)
	}
}

func TestResumeATSReportTransientParts(t *testing.T) {
	call := newResumeServer(&fakeResumes{})
	_, body := call("PUT", uploadBody("cv.txt", []byte("Go!")), nil)
	var put resumeDTO
	if err := json.Unmarshal([]byte(body), &put); err != nil {
		t.Fatal(err)
	}
	if put.ATS.Score != 80 || len(put.ATS.Checks) != 1 || put.ParsedText == nil || *put.ParsedText != "Go!\nsam@example.com" ||
		put.ATS.Contact[0].Value != "sam@example.com" || put.ATS.Contact[1].Found {
		t.Fatalf("upload response ATS = %+v, text %v", put.ATS, put.ParsedText)
	}

	// Later reads have the stored report only: no text, no contact values.
	_, body = call("GET", "", map[string]string{})
	if !strings.Contains(body, `"parsedText":null`) || strings.Contains(body, "sam@example.com") {
		t.Fatalf("GET leaked transient data: %s", body)
	}
	var get resumeDTO
	if err := json.Unmarshal([]byte(body), &get); err != nil {
		t.Fatal(err)
	}
	if get.ATS.Score != 80 || !get.ATS.Contact[0].Found || get.ATS.Contact[0].Value != "" {
		t.Fatalf("GET ATS = %+v", get.ATS)
	}
}

func TestResumeUploadTargetRole(t *testing.T) {
	f := &fakeResumes{}
	call := newResumeServer(f)
	body := func(target string) string {
		b, _ := json.Marshal(map[string]string{"filename": "cv.txt", "contentBase64": base64.StdEncoding.EncodeToString([]byte("Go!")), "targetRole": target})
		return string(b)
	}
	code, resp := call("PUT", body("  Senior Go Engineer "), nil)
	if code != 200 || f.gotTarget != "Senior Go Engineer" || !strings.Contains(resp, `"target":null`) {
		t.Fatalf("code %d, target %q, body %s", code, f.gotTarget, resp)
	}
	for _, bad := range []string{strings.Repeat("x", 101), "Go\nEngineer"} {
		f.gotTarget = "unchanged"
		if code, _ := call("PUT", body(bad), nil); code != 400 || f.gotTarget != "unchanged" {
			t.Errorf("target %q: code %d", bad, code)
		}
	}
	if code, _ := call("PUT", uploadBody("cv.txt", []byte("Go!")), nil); code != 200 || f.gotTarget != "" {
		t.Errorf("no target: code %d, got %q", code, f.gotTarget)
	}
}

func TestPresentTarget(t *testing.T) {
	if presentTarget(nil) != nil {
		t.Fatal("nil target must present as null")
	}
	d := presentTarget(&domain.TargetReport{Title: "Go Engineer", Recognized: true, Score: 70,
		Requirements: []domain.TargetRequirement{{Label: "Go", Kind: domain.ReqTitle, Met: true, Have: []string{"Go"}}},
		Suggestions:  []domain.TargetSuggestion{{Priority: domain.PriorityLow, Title: "Strong match", Detail: "x"}}})
	if d.Score != 70 || d.Roles == nil || d.Requirements[0].Options == nil || d.Suggestions[0].Priority != "low" {
		t.Fatalf("%+v", d)
	}
}

func TestResumeRetarget(t *testing.T) {
	f := &fakeResumes{}
	srv := NewHandler(Deps{Search: &fakeSearch{}, Resumes: f, AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin}})
	call := func(body string, headers map[string]string) (int, string) {
		if headers == nil {
			headers = map[string]string{"Content-Type": "application/json", "Origin": appOrigin}
		}
		rec := do(srv, "PUT", "/api/resume/target", headers, body)
		return rec.Code, rec.Body.String()
	}
	if code, _ := call(`{"targetRole":"Go Engineer"}`, nil); code != 404 {
		t.Fatalf("no resume: code %d, want 404", code)
	}
	newResumeServer(f)("PUT", uploadBody("cv.txt", []byte("Go!")), nil)
	code, resp := call(`{"targetRole":"  Senior Go Engineer "}`, nil)
	if code != 200 || f.gotTarget != "Senior Go Engineer" || !strings.Contains(resp, `"title":"Senior Go Engineer"`) ||
		!strings.Contains(resp, `"parsedText":null`) {
		t.Fatalf("code %d, target %q, body %s", code, f.gotTarget, resp)
	}
	if code, resp := call(`{"targetRole":""}`, nil); code != 200 || !strings.Contains(resp, `"target":null`) {
		t.Errorf("clearing: code %d, body %s", code, resp)
	}
	for _, c := range []struct {
		body    string
		headers map[string]string
		want    int
	}{
		{`{"targetRole":"Go\nEngineer"}`, nil, 400},
		{`{"targetRole":"` + strings.Repeat("x", 101) + `"}`, nil, 400},
		{`not json`, nil, 400},
		{`{"targetRole":"Go"}`, map[string]string{"Content-Type": "text/plain", "Origin": appOrigin}, 415},
		{`{"targetRole":"Go"}`, map[string]string{"Content-Type": "application/json", "Origin": "http://evil.example"}, 403},
		{`{"targetRole":"` + strings.Repeat("x", 20000) + `"}`, nil, 413},
	} {
		if code, _ := call(c.body, c.headers); code != c.want {
			t.Errorf("%.40s: code %d, want %d", c.body, code, c.want)
		}
	}
}
