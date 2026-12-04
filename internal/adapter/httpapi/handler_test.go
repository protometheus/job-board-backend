package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

type fakeSearch struct {
	calls  []usecase.SearchParams
	clears int
}

func (f *fakeSearch) Boards() []domain.Board {
	return []domain.Board{{ID: "remotive", Name: "Remotive", Homepage: "https://remotive.com"},
		{ID: "jobicy", Name: "Jobicy", Homepage: "https://jobicy.com"}}
}

func (f *fakeSearch) Search(_ context.Context, p usecase.SearchParams) (usecase.SearchPage, error) {
	f.calls = append(f.calls, p)
	age := 3.5
	last := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	return usecase.SearchPage{
		Jobs: []domain.RankedJob{{Job: domain.Job{ID: "remotive:1", Title: "Engineer", PostedAt: last, SearchText: "secret"},
			AgeDays: &age, RepostCount: 1, LastRepostedAt: &last}},
		Total: 1, Page: 1, Pages: 1, PageSize: 25, Sort: "relevance", MaxAge: "30",
		Sources: []usecase.SourceStatus{{Board: f.Boards()[0], Count: 1}, {Board: f.Boards()[1], Error: "Unavailable right now"}},
	}, nil
}

func (f *fakeSearch) ClearCache(context.Context) (int, error) {
	f.clears++
	return 7, nil
}

const host = "127.0.0.1:8080"
const appOrigin = "http://127.0.0.1:3000"

func newServer(f *fakeSearch) http.Handler {
	return NewHandler(Deps{Search: f, AllowedHosts: []string{host, "localhost:8080"}, AllowedOrigins: []string{appOrigin}})
}

func do(h http.Handler, method, target string, headers map[string]string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = host
	for k, v := range headers {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSecurityHeadersAndHealth(t *testing.T) {
	rec := do(newServer(&fakeSearch{}), "GET", "/healthz", nil, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("healthz = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("missing security headers: %v", rec.Header())
	}
}

func TestForeignHostIsRejected(t *testing.T) {
	if rec := do(newServer(&fakeSearch{}), "GET", "/api/boards", map[string]string{"Host": "evil.example:8080"}, ""); rec.Code != 403 {
		t.Errorf("foreign Host = %d, want 403 (DNS rebinding)", rec.Code)
	}
}

func TestSearchValidationAndPassThrough(t *testing.T) {
	f := &fakeSearch{}
	h := newServer(f)
	for _, bad := range []string{"/api/boards/search?q=x", "/api/boards/search?q=x&sources=remotive,evil",
		"/api/boards/search?q=x&q=y&sources=remotive", "/api/boards/search?sources=remotive&sort=evil",
		"/api/boards/search?sources=remotive&page=0", "/api/boards/search?sources=remotive&page=-1",
		"/api/boards/search?sources=remotive&maxAge=45"} {
		if rec := do(h, "GET", bad, nil, ""); rec.Code != 400 {
			t.Errorf("%s = %d, want 400", bad, rec.Code)
		}
	}
	if len(f.calls) != 0 {
		t.Fatal("invalid requests must not reach the use case")
	}
	rec := do(h, "GET", "/api/boards/search?q=%20go%20&location=USA&sources=remotive,jobicy&sort=newest&page=3&maxAge=7", nil, "")
	if rec.Code != 200 {
		t.Fatalf("valid search = %d %s", rec.Code, rec.Body)
	}
	do(h, "GET", "/api/boards/search?sources=remotive", nil, "")
	want := []usecase.SearchParams{
		{Keywords: "go", Location: "USA", Sources: []string{"remotive", "jobicy"}, Sort: "newest", Page: 3, MaxAge: "7"},
		{Keywords: "", Location: "", Sources: []string{"remotive"}, Sort: "relevance", Page: 1, MaxAge: "30"},
	}
	for i, w := range want {
		got := f.calls[i]
		if got.Keywords != w.Keywords || got.Location != w.Location || strings.Join(got.Sources, ",") != strings.Join(w.Sources, ",") ||
			got.Sort != w.Sort || got.Page != w.Page || got.MaxAge != w.MaxAge {
			t.Errorf("call %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestSearchResponseShape(t *testing.T) {
	rec := do(newServer(&fakeSearch{}), "GET", "/api/boards/search?sources=remotive", nil, "")
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"count", "jobs", "total", "page", "pages", "pageSize", "sort", "maxAge", "nearMaxCount", "sources", "cached", "searchedAt"} {
		if _, ok := body[key]; !ok {
			t.Errorf("response missing %q", key)
		}
	}
	job := body["jobs"].([]any)[0].(map[string]any)
	if _, leaked := job["searchText"]; leaked {
		t.Error("searchText must never be sent to clients")
	}
	if job["postedAt"] != "2026-11-30T00:00:00.000Z" || job["lastRepostedAt"] != "2026-11-30T00:00:00.000Z" || job["ageDays"] != 3.5 {
		t.Errorf("job = %v", job)
	}
	sources := body["sources"].([]any)
	if _, ok := sources[0].(map[string]any)["cached"]; !ok {
		t.Error("successful sources report cached")
	}
	if e := sources[1].(map[string]any)["error"]; e != "Unavailable right now" {
		t.Errorf("failed source error = %v", e)
	}
}

func TestCacheClearIsSameOriginJSONOnly(t *testing.T) {
	f := &fakeSearch{}
	h := newServer(f)
	post := func(headers map[string]string) int { return do(h, "POST", "/api/cache/clear", headers, "{}").Code }

	if code := post(map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}); code != 403 {
		t.Errorf("foreign Origin = %d", code)
	}
	if code := post(map[string]string{"Content-Type": "application/json"}); code != 403 {
		t.Errorf("missing Origin = %d", code)
	}
	if code := post(map[string]string{"Content-Type": "text/plain", "Origin": appOrigin}); code != 415 {
		t.Errorf("text/plain = %d", code)
	}
	if rec := do(h, "POST", "/api/cache/clear", map[string]string{"Content-Type": "application/json", "Origin": appOrigin}, "{nope"); rec.Code != 400 {
		t.Errorf("invalid JSON = %d", rec.Code)
	}
	if rec := do(h, "GET", "/api/cache/clear", nil, ""); rec.Code == 200 || f.clears != 0 {
		t.Errorf("GET must not clear (code %d, clears %d)", rec.Code, f.clears)
	}
	rec := do(h, "POST", "/api/cache/clear", map[string]string{"Content-Type": "application/json", "Origin": appOrigin}, "{}")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"cleared":7}` || f.clears != 1 {
		t.Errorf("clear = %d %s (clears %d)", rec.Code, rec.Body, f.clears)
	}
}

func TestUnknownRoutesAreJSON404(t *testing.T) {
	for _, path := range []string{"/", "/api/jobs", "/linkedin"} {
		rec := do(newServer(&fakeSearch{}), "GET", path, nil, "")
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
}
