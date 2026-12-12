// Package ollama reviews resumes with a language model served by a local
// Ollama. The resume text goes only to the loopback address it is given.
package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/protometheus/job-board-backend/internal/domain"
	"github.com/protometheus/job-board-backend/internal/usecase"
)

const (
	maxTextBytes     = 20000 // about 5000 tokens, inside the 8192-token window
	maxReplyBytes    = 1 << 20
	maxSuggestions   = 12
	maxTitleRunes    = 80
	maxDetailRunes   = 300
	maxOriginalBytes = 400
	requestTimeout   = 150 * time.Second // CPU-only models are slow; the handler extends its write deadline to match
)

// ErrTooLong means the text is more than the model's window can take.
var ErrTooLong = errors.New("resume text too long for the model")

// Reviewer implements usecase.Reviewer with one chat call per review.
type Reviewer struct {
	baseURL, model string
	client         *http.Client
}

// New builds a Reviewer for the Ollama at baseURL (a loopback URL, checked by
// config) running model.
func New(baseURL, model string) *Reviewer {
	return &Reviewer{baseURL: strings.TrimRight(baseURL, "/"), model: model,
		client: &http.Client{Timeout: requestTimeout, CheckRedirect: noRedirect}}
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

type chatRequest struct {
	Model     string          `json:"model"`
	Messages  []message       `json:"messages"`
	Stream    bool            `json:"stream"`
	Think     bool            `json:"think"`
	Format    json.RawMessage `json:"format"`
	KeepAlive string          `json:"keep_alive"`
	Options   map[string]any  `json:"options"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatReply struct {
	Message message `json:"message"`
}

type modelDraft struct {
	Kind, Title, Detail, Original, Replacement string
}

type modelOutput struct {
	Suggestions []modelDraft `json:"suggestions"`
}

// Review implements usecase.Reviewer.
func (r *Reviewer) Review(ctx context.Context, text, targetRole string) (usecase.Review, error) {
	if len(text) > maxTextBytes {
		return usecase.Review{}, ErrTooLong
	}
	content, err := r.chat(ctx, text, targetRole)
	if err != nil {
		return usecase.Review{}, err
	}
	var out modelOutput
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return usecase.Review{}, errors.New("model reply is not the expected JSON")
	}
	s := domain.LocateDrafts(text, cleanDrafts(out.Suggestions))
	return usecase.Review{Suggestions: s, Score: domain.ReviewScore(text, s)}, nil
}

func (r *Reviewer) chat(ctx context.Context, text, targetRole string) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model: r.model, Stream: false, Think: false, Format: json.RawMessage(responseSchema), KeepAlive: "30m",
		Options: map[string]any{"temperature": 0.2, "num_ctx": 8192},
		Messages: []message{{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt(text, targetRole)}},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return "", errors.New("local model unreachable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("local model returned HTTP %d", res.StatusCode)
	}
	var reply chatReply
	if err := json.NewDecoder(io.LimitReader(res.Body, maxReplyBytes)).Decode(&reply); err != nil {
		return "", errors.New("local model reply unreadable")
	}
	return reply.Message.Content, nil
}

// cleanDrafts turns the model's suggestions into drafts, dropping any that are
// unusable and trimming the rest to sane sizes. The model's text is untrusted.
func cleanDrafts(in []modelDraft) []domain.Draft {
	var out []domain.Draft
	for _, m := range in {
		if len(out) == maxSuggestions {
			break
		}
		if m.Original == "" || len(m.Original) > maxOriginalBytes || strings.ContainsAny(m.Original, "\n\r") {
			continue
		}
		d := domain.Draft{Title: clip(m.Title, maxTitleRunes), Detail: clip(m.Detail, maxDetailRunes), Original: m.Original}
		if m.Kind == "fix" {
			rep := strings.TrimSpace(m.Replacement)
			if rep == "" || len(rep) > 2*len(m.Original)+200 || strings.ContainsFunc(rep, unicode.IsControl) ||
				inventsNumbers(m.Original, rep) {
				continue
			}
			d.Replacement = &rep
		}
		if d.Title == "" {
			continue
		}
		out = append(out, d)
	}
	return out
}

var numberRe = regexp.MustCompile(`(?i)\d+(?:[.,]\d+)?|\b(?:two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|twenty|thirty|forty|fifty|hundred|thousand|million|billion|dozens?|double|triple|half)\b`)

// inventsNumbers reports whether rep has a number (digits or a word such as
// "three" or "dozens") that original lacks: a
// rewrite may not add facts, and a made-up metric is the worst kind.
func inventsNumbers(original, rep string) bool {
	had := map[string]bool{}
	for _, n := range numberRe.FindAllString(original, -1) {
		had[strings.ToLower(n)] = true
	}
	for _, n := range numberRe.FindAllString(rep, -1) {
		if !had[strings.ToLower(n)] {
			return true
		}
	}
	return false
}

func clip(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	return string([]rune(s)[:maxRunes])
}
