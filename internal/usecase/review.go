package usecase

import (
	"context"
	"log/slog"

	"github.com/protometheus/job-board-backend/internal/domain"
)

// Review is the outcome of reviewing a resume text.
type Review struct {
	Suggestions []domain.Suggestion
	Score       int // 0–100
}

// Reviewer reviews resume text. RuleReviewer is the rule-based implementation;
// another (say, a model-backed one) can implement the same port.
type Reviewer interface {
	Review(ctx context.Context, text, targetRole string) (Review, error)
}

// RuleReviewer reviews with the domain's rules. It keeps no state.
type RuleReviewer struct{}

// Review implements Reviewer.
func (RuleReviewer) Review(_ context.Context, text, targetRole string) (Review, error) {
	s := domain.ReviewResume(text, targetRole)
	return Review{Suggestions: s, Score: domain.ReviewScore(text, s)}, nil
}

// ReviewService is the stateless resume review use case: the text is neither
// stored nor logged.
type ReviewService struct{ reviewer Reviewer }

// NewReviewService builds the review use case around a Reviewer.
func NewReviewService(r Reviewer) *ReviewService { return &ReviewService{reviewer: r} }

// Review returns span-level suggestions for text, with skills missing for
// targetRole flagged when it isn't empty.
func (s *ReviewService) Review(ctx context.Context, text, targetRole string) (Review, error) {
	return s.reviewer.Review(ctx, text, targetRole)
}

// FallbackReviewer asks Primary first and uses Fallback when Primary fails, so
// a model that is down never leaves the user without a review. The failure is
// logged without the text.
type FallbackReviewer struct {
	Primary, Fallback Reviewer
	Log               *slog.Logger
}

// Review implements Reviewer.
func (f FallbackReviewer) Review(ctx context.Context, text, targetRole string) (Review, error) {
	r, err := f.Primary.Review(ctx, text, targetRole)
	if err == nil {
		return r, nil
	}
	if ctx.Err() != nil {
		return Review{}, ctx.Err()
	}
	f.Log.Warn("model review failed, using the rules", "error", err)
	return f.Fallback.Review(ctx, text, targetRole)
}
