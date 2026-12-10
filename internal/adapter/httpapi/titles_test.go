package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTitleSuggestions(t *testing.T) {
	srv := NewHandler(Deps{Search: &fakeSearch{}, AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin}})
	get := func(target string) (int, []string, string) {
		rec := do(srv, "GET", target, nil, "")
		var body struct {
			Titles []string `json:"titles"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Titles, rec.Body.String()
	}
	code, titles, raw := get("/api/titles?q=BACK")
	if code != 200 || len(titles) != 8 || titles[0] != "Backend Engineer" {
		t.Fatalf("q=BACK: %d %s", code, raw)
	}
	if code, titles, raw = get("/api/titles"); code != 200 || len(titles) != 8 {
		t.Fatalf("no q: %d %s", code, raw)
	}
	if code, titles, _ = get("/api/titles?q=data&limit=3"); code != 200 || len(titles) != 3 {
		t.Fatalf("limit=3: %d %v", code, titles)
	}
	if code, titles, raw = get("/api/titles?q=zzz"); code != 200 || titles == nil || !strings.Contains(raw, `"titles":[]`) {
		t.Fatalf("no match must be an empty list: %d %s", code, raw)
	}
	if code, _, _ = get("/api/titles?q=" + strings.Repeat("a", 5000)); code != 200 {
		t.Fatalf("long q is capped, not rejected: %d", code)
	}
	for _, bad := range []string{"?q=a&q=b", "?limit=0", "?limit=21", "?limit=100", "?limit=x", "?limit=-1", "?limit=1&limit=2"} {
		if code, _, _ := get("/api/titles" + bad); code != 400 {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}
	if rec := do(srv, "POST", "/api/titles", map[string]string{"Origin": appOrigin, "Content-Type": "application/json"}, "{}"); rec.Code == 200 {
		t.Errorf("POST must not be served: %d", rec.Code)
	}
}
