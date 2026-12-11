package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

type stubReviewer struct {
	r   Review
	err error
}

func (s stubReviewer) Review(context.Context, string, string) (Review, error) { return s.r, s.err }

func TestFallbackReviewerUsesRulesWhenModelFails(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f := FallbackReviewer{Primary: stubReviewer{err: errors.New("down")}, Fallback: RuleReviewer{}, Log: log}
	r, err := f.Review(context.Background(), "I utilized  Go", "")
	if err != nil || len(r.Suggestions) == 0 {
		t.Fatalf("want the rule suggestions, got %+v, %v", r, err)
	}
	ok := FallbackReviewer{Primary: stubReviewer{r: Review{Score: 7}}, Fallback: RuleReviewer{}, Log: log}
	if r, _ := ok.Review(context.Background(), "x", ""); r.Score != 7 {
		t.Errorf("a working model's review is used as is: %+v", r)
	}
}

func TestFallbackReviewerStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := FallbackReviewer{Primary: stubReviewer{err: errors.New("x")}, Fallback: RuleReviewer{}, Log: slog.Default()}
	if _, err := f.Review(ctx, "x", ""); err == nil {
		t.Error("a cancelled request must not fall back")
	}
}
