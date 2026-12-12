package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const resume = "Experience\n- Responsible for the billing service\n- Built dashboards\n"

func fakeOllama(t *testing.T, content string, status int, gotBody *chatRequest) *Reviewer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path %s", r.URL.Path)
		}
		if gotBody != nil {
			_ = json.NewDecoder(r.Body).Decode(gotBody)
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(chatReply{Message: message{Role: "assistant", Content: content}})
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "test-model")
}

func TestReviewLocatesModelSuggestions(t *testing.T) {
	reply := `{"suggestions":[
	 {"kind":"fix","title":"Show impact","detail":"Name the result.","original":"Responsible for the billing service","replacement":"Owned the billing service"},
	 {"kind":"flag","title":"Add a metric","detail":"How many dashboards?","original":"Built dashboards","replacement":""},
	 {"kind":"fix","title":"Invented","detail":"x","original":"not in the resume","replacement":"y"},
	 {"kind":"fix","title":"Multi-line","detail":"x","original":"Experience\n- Responsible","replacement":"y"}]}`
	var got chatRequest
	r := fakeOllama(t, reply, 200, &got)
	rev, err := r.Review(context.Background(), resume, "Backend Engineer")
	if err != nil {
		t.Fatal(err)
	}
	if len(rev.Suggestions) != 2 {
		t.Fatalf("want 2 located suggestions, got %+v", rev.Suggestions)
	}
	s := rev.Suggestions[0]
	if resume[s.Start:s.End] != s.Original || s.Replacement == nil || *s.Replacement != "Owned the billing service" {
		t.Errorf("first suggestion %+v", s)
	}
	if rev.Suggestions[1].Replacement != nil {
		t.Error("a flag must have no replacement")
	}
	if got.Think || got.Stream || got.Model != "test-model" || !strings.Contains(got.Messages[1].Content, "Target role: Backend Engineer") {
		t.Errorf("request = %+v", got)
	}
}

func TestReviewErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := fakeOllama(t, `{"suggestions":[]}`, 500, nil).Review(ctx, resume, ""); err == nil {
		t.Error("an HTTP error must fail the review")
	}
	if _, err := fakeOllama(t, `not json`, 200, nil).Review(ctx, resume, ""); err == nil {
		t.Error("an unreadable reply must fail the review")
	}
	if _, err := fakeOllama(t, `{}`, 200, nil).Review(ctx, strings.Repeat("a", maxTextBytes+1), ""); err != ErrTooLong {
		t.Errorf("long text: %v", err)
	}
	if _, err := New("http://127.0.0.1:1", "m").Review(ctx, resume, ""); err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("an unreachable model fails with a generic error: %v", err)
	}
}

func TestCleanDraftsCapsAndSanitizes(t *testing.T) {
	var in []modelDraft
	for i := 0; i < 20; i++ {
		in = append(in, modelDraft{Kind: "flag", Title: "t\x07" + strings.Repeat("é", 200), Original: "x"})
	}
	out := cleanDrafts(in)
	if len(out) != maxSuggestions || strings.ContainsRune(out[0].Title, '\x07') || len([]rune(out[0].Title)) > maxTitleRunes {
		t.Errorf("got %d drafts, title %q", len(out), out[0].Title)
	}
}

func TestInventedNumbersAreDropped(t *testing.T) {
	in := []modelDraft{
		{Kind: "fix", Title: "a", Original: "Built dashboards", Replacement: "Built dashboards used by 50+ people"},
		{Kind: "fix", Title: "b", Original: "Cut load time from 12s to 2s", Replacement: "Reduced load time from 12s to 2s"},
		{Kind: "fix", Title: "c", Original: "Led a team", Replacement: "Led a team of three engineers"},
		{Kind: "fix", Title: "d", Original: "Led three teams", Replacement: "Directed Three teams"},
	}
	out := cleanDrafts(in)
	if len(out) != 2 || out[0].Title != "b" || out[1].Title != "d" {
		t.Errorf("want only the rewrite that adds no numbers, got %+v", out)
	}
}
