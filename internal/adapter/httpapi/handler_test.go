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
		Total: 1, Page: 1, PageSize: 25, HasMore: true, Sort: "relevance", MaxAge: "30",
		Sources: []usecase.SourceStatus{{Board: f.Boards()[0], Count: 1}, {Board: f.Boards()[1], Error: "Unavailable right now"}},
	}, nil
}

func (f *fakeSearch) ClearCache(context.Context) (int, error) {
	f.clears++
	return 7, nil
}

const host = "127.0.0.1:8080"
const appOrigin = "http://127.0.0.1:3000"

type fakeStatus struct{ report usecase.StatusReport }

func (f fakeStatus) Status(context.Context) usecase.StatusReport { return f.report }

func newServer(f *fakeSearch) http.Handler {
	return NewHandler(Deps{Search: f, AllowedHosts: []string{host, "localhost:8080"}, AllowedOrigins: []string{appOrigin}})
}

func newServerWithStatus(r usecase.StatusReport) http.Handler {
	return NewHandler(Deps{Search: &fakeSearch{}, Status: fakeStatus{r}, AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin}})
}

func TestStatusPage(t *testing.T) {
	h := newServerWithStatus(usecase.StatusReport{State: usecase.StateOK})

	page := do(h, "GET", "/status", nil, "")
	if page.Code != 200 || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(page.Body.String(), `<script src="/status/status.js">`) {
		t.Fatalf("page = %d %q", page.Code, page.Header().Get("Content-Type"))
	}
	csp := page.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'self'", "connect-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("page CSP %q missing %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(page.Body.String(), "<script>") || strings.Contains(page.Body.String(), "style=") {
		t.Error("the page must not use inline scripts or styles")
	}

	for path, ctype := range map[string]string{"/status/status.js": "text/javascript", "/status/status.css": "text/css"} {
		rec := do(h, "GET", path, nil, "")
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), ctype) || rec.Body.Len() == 0 {
			t.Errorf("%s = %d %q", path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	if js := do(h, "GET", "/status/status.js", nil, "").Body.String(); strings.Contains(js, "innerHTML") {
		t.Error("the page script must render with textContent, never innerHTML")
	}

	root := do(h, "GET", "/", nil, "")
	if root.Code != http.StatusFound || root.Header().Get("Location") != "/status" {
		t.Errorf("/ = %d → %q, want redirect to /status", root.Code, root.Header().Get("Location"))
	}
	if rec := do(h, "GET", "/status", map[string]string{"Host": "evil.example:8080"}, ""); rec.Code != 403 {
		t.Errorf("the page must keep the Host guard, got %d", rec.Code)
	}
	if rec := do(h, "GET", "/api/boards", nil, ""); rec.Header().Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" {
		t.Errorf("JSON responses keep the strict CSP, got %q", rec.Header().Get("Content-Security-Policy"))
	}
	if rec := do(newServer(&fakeSearch{}), "GET", "/status", nil, ""); rec.Code != 404 {
		t.Errorf("without a status reporter there is no page, got %d", rec.Code)
	}
}

func TestStatusEndpoint(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	fetched := started.Add(time.Hour)
	report := usecase.StatusReport{State: usecase.StateDegraded, Version: "go1.27.4", StartedAt: started,
		CheckedAt: started.Add(2 * time.Hour), Storage: usecase.StorageStatus{OK: true, CacheEntries: 4, HistoryPostings: 9},
		Searches: usecase.SearchActivity{Total: 3, Cached: 1, LastAt: fetched},
		Boards: []usecase.BoardActivity{
			{Board: domain.Board{ID: "a", Name: "A"}, Fetches: 2, LastFetchAt: fetched, LastSuccessAt: fetched, LastJobCount: 40},
			{Board: domain.Board{ID: "b", Name: "B"}, Fetches: 1, Failures: 1, LastFetchAt: fetched, LastError: "HTTP 404"},
			{Board: domain.Board{ID: "c", Name: "C"}},
		}}
	rec := do(newServerWithStatus(report), "GET", "/api/status", nil, "")
	if rec.Code != 200 {
		t.Fatalf("status code = %d", rec.Code)
	}
	var body statusDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "degraded" || body.UptimeSeconds != 7200 || body.Version != "go1.27.4" || body.StartedAt != "2026-12-04T10:00:00.000Z" {
		t.Errorf("body = %+v", body)
	}
	if !body.Storage.OK || body.Storage.CacheEntries != 4 || body.Searches.Total != 3 || body.Searches.Cached != 1 {
		t.Errorf("storage/searches = %+v %+v", body.Storage, body.Searches)
	}
	if body.Summary.Healthy != 1 || body.Summary.Failing != 1 || body.Summary.Idle != 1 {
		t.Errorf("summary = %+v", body.Summary)
	}
	if s := []string{body.Boards[0].State, body.Boards[1].State, body.Boards[2].State}; s[0] != "ok" || s[1] != "failing" || s[2] != "idle" {
		t.Errorf("board states = %v", s)
	}
	if body.Boards[1].LastError != "HTTP 404" || body.Boards[2].LastFetchAt != "" {
		t.Errorf("boards = %+v", body.Boards)
	}

	report.State = usecase.StateDown
	if rec := do(newServerWithStatus(report), "GET", "/api/status", nil, ""); rec.Code != 503 {
		t.Errorf("down → %d, want 503", rec.Code)
	}
	if rec := do(newServerWithStatus(report), "GET", "/api/status", map[string]string{"Host": "evil.example:8080"}, ""); rec.Code != 403 {
		t.Errorf("status endpoint must keep the Host guard, got %d", rec.Code)
	}
	if rec := do(newServer(&fakeSearch{}), "GET", "/api/status", nil, ""); rec.Code != 404 {
		t.Errorf("without a status reporter the route is absent, got %d", rec.Code)
	}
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
	if body["hasMore"] != true {
		t.Error("hasMore must be sent so the page can offer Load more")
	}
	for _, key := range []string{"count", "jobs", "total", "page", "pageSize", "hasMore", "sort", "maxAge", "nearMaxCount", "sources", "cached", "searchedAt"} {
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
