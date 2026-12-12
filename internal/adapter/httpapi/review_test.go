package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/protometheus/job-board-backend/internal/domain"
	"github.com/protometheus/job-board-backend/internal/usecase"
)

type fakeReviews struct{ gotText, gotTarget string }

func (f *fakeReviews) Review(_ context.Context, text, target string) (usecase.Review, error) {
	f.gotText, f.gotTarget = text, target
	one := "used"
	return usecase.Review{Score: 90, Suggestions: []domain.Suggestion{
		{ID: "aaa", Rule: "wordy", Title: "Use a simpler word", Detail: "d", Start: 0, End: 8, Original: "utilized", Replacement: &one},
		{ID: "bbb", Rule: "no-numbers", Title: "Add a number", Detail: "d", Start: 9, End: 20, Original: "Built a thing"},
	}}, nil
}

const reviewPath = "/api/resume/review"

var jsonFromApp = map[string]string{"Content-Type": "application/json", "Origin": appOrigin}

func newReviewServer(f *fakeReviews) http.Handler {
	return NewHandler(Deps{Search: &fakeSearch{}, Resumes: &fakeResumes{}, Reviews: f,
		AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin, "chrome-extension://abc"}})
}

func TestReviewResponseShape(t *testing.T) {
	f := &fakeReviews{}
	rec := do(newReviewServer(f), "POST", reviewPath, jsonFromApp, `{"text":"utilized go","targetRole":" Go Developer "}`)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if f.gotText != "utilized go" || f.gotTarget != "Go Developer" {
		t.Errorf("use case got %q / %q", f.gotText, f.gotTarget)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil || len(raw) != 2 {
		t.Fatalf("want exactly suggestions and score, got %s", rec.Body)
	}
	var got struct {
		Suggestions []map[string]any `json:"suggestions"`
		Score       int              `json:"score"`
	}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Score != 90 || len(got.Suggestions) != 2 {
		t.Fatalf("unexpected body %s", rec.Body)
	}
	for _, k := range []string{"id", "rule", "title", "detail", "start", "end", "original", "replacement"} {
		if _, ok := got.Suggestions[0][k]; !ok {
			t.Errorf("suggestion lacks %q", k)
		}
	}
	if got.Suggestions[0]["replacement"] != "used" || got.Suggestions[1]["replacement"] != nil {
		t.Errorf("replacement should be a string, or null for a flag: %v", got.Suggestions)
	}
}

func TestReviewDismissedAreFiltered(t *testing.T) {
	srv := newReviewServer(&fakeReviews{})
	rec := do(srv, "POST", reviewPath, jsonFromApp, `{"text":"x","dismissed":["aaa"]}`)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"aaa"`) || !strings.Contains(rec.Body.String(), `"bbb"`) {
		t.Errorf("dismissed id should be gone, other kept: %d %s", rec.Code, rec.Body)
	}
	rec = do(srv, "POST", reviewPath, jsonFromApp, `{"text":"x","dismissed":["aaa","bbb"]}`)
	if !strings.Contains(rec.Body.String(), `"suggestions":[]`) {
		t.Errorf("all dismissed should give an empty list, not null: %s", rec.Body)
	}
}

func TestReviewRejectsBadRequests(t *testing.T) {
	srv := newReviewServer(&fakeReviews{})
	ext := map[string]string{"Content-Type": "application/json", "Origin": "chrome-extension://abc"}
	big := `{"text":"` + strings.Repeat("a", maxReviewBodyBytes) + `"}`
	tests := []struct {
		name, body string
		headers    map[string]string
		want       int
	}{
		{"extension origin", `{"text":"x"}`, ext, 200},
		{"wrong origin", `{"text":"x"}`, map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}, 403},
		{"no origin", `{"text":"x"}`, map[string]string{"Content-Type": "application/json"}, 403},
		{"not json type", `{"text":"x"}`, map[string]string{"Content-Type": "text/plain", "Origin": appOrigin}, 415},
		{"too large", big, jsonFromApp, 413},
		{"bad json", `{"text":`, jsonFromApp, 400},
		{"long target", `{"text":"x","targetRole":"` + strings.Repeat("a", 101) + `"}`, jsonFromApp, 400},
		{"long dismissed id", `{"text":"x","dismissed":["` + strings.Repeat("a", 65) + `"]}`, jsonFromApp, 400},
	}
	for _, tc := range tests {
		if rec := do(srv, "POST", reviewPath, tc.headers, tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d (%s)", tc.name, rec.Code, tc.want, rec.Body)
		}
	}
	if rec := do(srv, "GET", reviewPath, nil, ""); rec.Code != 404 {
		t.Errorf("GET has no route (404), got %d", rec.Code)
	}
}

// deadlineRecorder records the write deadline the handler asks for.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error { d.deadline = t; return nil }

func TestReviewExtendsWriteDeadlineForSlowModels(t *testing.T) {
	req := httptest.NewRequest("POST", reviewPath, strings.NewReader(`{"text":"x"}`))
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", appOrigin)
	rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	newReviewServer(&fakeReviews{}).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if got := time.Until(rec.deadline); got < reviewWriteTimeout-5*time.Second || got > reviewWriteTimeout {
		t.Errorf("write deadline is %v ahead, want about %v", got, reviewWriteTimeout)
	}
}
