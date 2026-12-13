//go:build integration

package integration

import (
	"net/url"
	"strings"
	"testing"
)

func TestHealthz(t *testing.T) {
	r := get(t, "/healthz")
	wantStatus(t, r, 200)
	if r.json(t)["status"] != "ok" {
		t.Errorf("body = %s", r.body)
	}
}

func TestStatusPageAndEndpoint(t *testing.T) {
	page := get(t, "/status")
	wantStatus(t, page, 200)
	if !strings.HasPrefix(page.contentType, "text/html") || !strings.Contains(string(page.body), "<script") {
		t.Errorf("/status = %q", page.contentType)
	}
	r := get(t, "/api/status")
	wantStatus(t, r, 200)
	body := r.json(t)
	if s := body["status"]; s != "ok" && s != "degraded" {
		t.Errorf("service state = %v", s)
	}
	for _, key := range []string{"version", "startedAt", "storage", "searches", "boards"} {
		if _, ok := body[key]; !ok {
			t.Errorf("/api/status lacks %q", key)
		}
	}
}

// boardIDs returns the ids of the configured boards.
func boardIDs(t *testing.T) []string {
	t.Helper()
	r := get(t, "/api/boards")
	wantStatus(t, r, 200)
	list, _ := r.json(t)["boards"].([]any)
	if len(list) < 5 {
		t.Fatalf("got %d boards, want at least 5", len(list))
	}
	var ids []string
	for _, b := range list {
		board := b.(map[string]any)
		id, _ := board["id"].(string)
		if id == "" || board["name"] == "" || !strings.HasPrefix(board["homepage"].(string), "https://") {
			t.Errorf("malformed board %v", board)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestSearchReturnsUSRemoteFriendlyJobs(t *testing.T) {
	q := url.Values{"sources": {strings.Join(boardIDs(t), ",")}, "q": {"software engineer"}, "maxAge": {"90"}}
	r := call(t, "GET", "/api/boards/search?"+q.Encode(), nil, nil, 0)
	wantStatus(t, r, 200)
	body := r.json(t)
	for _, key := range []string{"jobs", "total", "page", "pageSize", "nearMaxCount", "sources"} {
		if _, ok := body[key]; !ok {
			t.Errorf("search response lacks %q", key)
		}
	}
	sources, _ := body["sources"].([]any)
	failed := 0
	for _, s := range sources {
		if s.(map[string]any)["error"] != nil {
			failed++
		}
	}
	if len(sources) == 0 || failed == len(sources) {
		t.Fatalf("no board answered: %v", sources)
	}
	jobs, _ := body["jobs"].([]any)
	if len(jobs) == 0 {
		t.Log("the boards returned no matching jobs right now")
	}
	for _, j := range jobs {
		job := j.(map[string]any)
		for _, field := range []string{"url", "applyUrl"} {
			if u, _ := job[field].(string); u != "" && !strings.HasPrefix(u, "https://") {
				t.Errorf("job %v: %s %q is not https", job["id"], field, u)
			}
		}
		if wt := job["workplaceType"]; wt != "Remote" && wt != "Hybrid" {
			t.Errorf("job %v: workplaceType = %v", job["id"], wt)
		}
		if _, leaked := job["searchText"]; leaked {
			t.Errorf("job %v leaks searchText", job["id"])
		}
	}
}

func TestTitles(t *testing.T) {
	r := get(t, "/api/titles?q=engineer&limit=5")
	wantStatus(t, r, 200)
	titles, _ := r.json(t)["titles"].([]any)
	if len(titles) == 0 || len(titles) > 5 {
		t.Errorf("titles = %v", titles)
	}
}

func TestRequestsFromOtherOriginsAreRejected(t *testing.T) {
	const path = "/api/cache/clear"
	json := map[string]string{"Content-Type": "application/json"}
	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"no Origin", json, 403},
		{"foreign Origin", map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}, 403},
		{"wrong content type", map[string]string{"Content-Type": "text/plain", "Origin": extensionOrigin}, 415},
	}
	for _, c := range cases {
		if r := call(t, "POST", path, c.headers, []byte("{}"), 0); r.status != c.want {
			t.Errorf("%s: status %d, want %d", c.name, r.status, c.want)
		}
	}
	if r := call(t, "GET", path, nil, nil, 0); r.status == 200 {
		t.Error("GET must not clear the cache")
	}
}

func TestCacheClear(t *testing.T) {
	r := send(t, "POST", "/api/cache/clear", map[string]any{})
	wantStatus(t, r, 200)
	if _, ok := r.json(t)["cleared"].(float64); !ok {
		t.Errorf("body = %s", r.body)
	}
}
