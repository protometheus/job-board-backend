package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/protometheus/job-board-backend/internal/usecase"
)

// ReviewManager is what the HTTP layer needs from the review use case.
type ReviewManager interface {
	Review(ctx context.Context, text, targetRole string) (usecase.Review, error)
}

const reviewWriteTimeout = 170 * time.Second

const (
	maxDismissed      = 2000
	maxDismissedIDLen = 64
)

type reviewRequest struct {
	Text       string   `json:"text"`
	TargetRole string   `json:"targetRole"`
	Dismissed  []string `json:"dismissed"` // ids the user already waved off
}

type suggestionDTO struct {
	ID          string  `json:"id"`
	Rule        string  `json:"rule"`
	Title       string  `json:"title"`
	Detail      string  `json:"detail"`
	Start       int     `json:"start"` // UTF-16 code units
	End         int     `json:"end"`
	Original    string  `json:"original"`
	Replacement *string `json:"replacement"` // null: flag only
}

type reviewDTO struct {
	Suggestions []suggestionDTO `json:"suggestions"`
	Score       int             `json:"score"`
}

// reviewResume: POST /api/resume/review with JSON {text, targetRole?, dismissed?}.
// Stateless: the text is reviewed and forgotten, never stored or logged.
func (h *handler) reviewResume(w http.ResponseWriter, r *http.Request) {
	body, ok := readJSONBody(w, r, maxReviewBodyBytes)
	if !ok {
		return
	}
	var req reviewRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	target := strings.TrimSpace(req.TargetRole)
	if !validTargetRole(target) || !validDismissed(req.Dismissed) {
		writeError(w, http.StatusBadRequest, "targetRole must be a job title of at most 100 characters, and dismissed a list of ids")
		return
	}
	// A local model can take longer than the server's write timeout.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(reviewWriteTimeout))
	review, err := h.reviews.Review(r.Context(), req.Text, target)
	if err != nil {
		h.fail(w, err)
		return
	}
	hidden := make(map[string]bool, len(req.Dismissed))
	for _, id := range req.Dismissed {
		hidden[id] = true
	}
	dto := reviewDTO{Suggestions: []suggestionDTO{}, Score: review.Score}
	for _, s := range review.Suggestions {
		if !hidden[s.ID] {
			dto.Suggestions = append(dto.Suggestions, suggestionDTO(s))
		}
	}
	writeJSON(w, http.StatusOK, dto)
}

func validDismissed(ids []string) bool {
	if len(ids) > maxDismissed {
		return false
	}
	for _, id := range ids {
		if len(id) > maxDismissedIDLen {
			return false
		}
	}
	return true
}
