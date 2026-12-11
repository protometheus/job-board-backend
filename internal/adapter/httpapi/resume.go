package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/protometheus/job-board-backend/internal/domain"
	"github.com/protometheus/job-board-backend/internal/usecase"
)

// ResumeManager is what the HTTP layer needs from the resume use case.
type ResumeManager interface {
	Upload(ctx context.Context, filename string, content []byte, targetRole string) (usecase.StoredResume, domain.ATSView, error)
	Get(ctx context.Context) (usecase.StoredResume, bool, error)
	Retarget(ctx context.Context, title string) (usecase.StoredResume, bool, error)
	EditSkills(ctx context.Context, add, remove []string) (usecase.StoredResume, bool, error)
	Delete(ctx context.Context) (bool, error)
}

// maxResumeBodyBytes fits a usecase.MaxResumeBytes (10 MB) file in base64
// (4/3 larger, about 13.3 MB) plus the JSON around it. Every other route keeps
// maxBodyBytes.
const maxResumeBodyBytes = 14 << 20

// maxReviewBodyBytes caps POST /api/resume/review: a resume's plain text with
// room for JSON escaping. The route stores nothing and sends nothing out.
const maxReviewBodyBytes = 256 << 10

const maxFilenameRunes = 200

func registerResumeRoutes(mux *http.ServeMux, h *handler) {
	mux.HandleFunc("GET /api/resume", h.getResume)
	mux.HandleFunc("PUT /api/resume", h.uploadResume)
	mux.HandleFunc("PUT /api/resume/target", h.retargetResume)
	registerSkillRoutes(mux, h)
	if h.reviews != nil {
		mux.HandleFunc("POST /api/resume/review", h.reviewResume)
	}
	mux.HandleFunc("DELETE /api/resume", h.deleteResume)
}

// readJSONBody enforces a JSON content type and a size cap, writing the error
// response itself when it returns false.
func readJSONBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
		return nil, false
	}
	if len(strings.TrimSpace(string(body))) > 0 && !json.Valid(body) {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return nil, false
	}
	return body, true
}

// getResume: GET /api/resume returns the saved interpretation, or 404.
func (h *handler) getResume(w http.ResponseWriter, r *http.Request) {
	saved, ok, err := h.resumes.Get(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "No resume uploaded")
		return
	}
	writeJSON(w, http.StatusOK, presentResume(saved, nil))
}

type uploadRequest struct {
	Filename      string `json:"filename"`
	ContentBase64 string `json:"contentBase64"`
	TargetRole    string `json:"targetRole"` // optional job title to compare the resume with
}

// validTargetRole accepts an empty or short, printable job title.
func validTargetRole(s string) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > domain.MaxTargetTitleRunes {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// uploadResume: PUT /api/resume with JSON {filename, contentBase64, targetRole?}.
func (h *handler) uploadResume(w http.ResponseWriter, r *http.Request) {
	body, ok := readJSONBody(w, r, maxResumeBodyBytes)
	if !ok {
		return
	}
	var req uploadRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	name := baseName(strings.TrimSpace(req.Filename))
	if name == "" || utf8.RuneCountInString(name) > maxFilenameRunes || !utf8.ValidString(name) {
		writeError(w, http.StatusBadRequest, "filename must be 1–200 characters")
		return
	}
	target := strings.TrimSpace(req.TargetRole)
	if !validTargetRole(target) {
		writeError(w, http.StatusBadRequest, "targetRole must be a job title of at most 100 characters")
		return
	}
	content, err := base64.StdEncoding.DecodeString(req.ContentBase64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "contentBase64 must be base64")
		return
	}
	saved, view, err := h.resumes.Upload(r.Context(), name, content, target)
	if err != nil {
		h.failResume(w, err)
		return
	}
	// The parsed text and contact values go out once, here; they're never stored.
	writeJSON(w, http.StatusOK, presentResume(saved, &view))
}

// retargetResume: PUT /api/resume/target with JSON {targetRole}. Scores the
// saved resume against a new job title without a re-upload; an empty title
// clears the target. 404 when no resume is saved.
func (h *handler) retargetResume(w http.ResponseWriter, r *http.Request) {
	body, ok := readJSONBody(w, r, maxBodyBytes)
	if !ok {
		return
	}
	var req struct {
		TargetRole string `json:"targetRole"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	target := strings.TrimSpace(req.TargetRole)
	if !validTargetRole(target) {
		writeError(w, http.StatusBadRequest, "targetRole must be a job title of at most 100 characters")
		return
	}
	saved, found, err := h.resumes.Retarget(r.Context(), target)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "No resume uploaded")
		return
	}
	writeJSON(w, http.StatusOK, presentResume(saved, nil))
}

// deleteResume: DELETE /api/resume (JSON body "{}", like every state change).
func (h *handler) deleteResume(w http.ResponseWriter, r *http.Request) {
	if _, ok := readJSONBody(w, r, maxBodyBytes); !ok {
		return
	}
	deleted, err := h.resumes.Delete(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": deleted})
}

func (h *handler) failResume(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, usecase.ErrResumeTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "Resume files can be at most 10 MB")
	case errors.Is(err, usecase.ErrUnsupportedResume):
		writeError(w, http.StatusUnsupportedMediaType, "Upload a .pdf, .docx, .txt or .md file")
	case errors.Is(err, usecase.ErrUnreadableResume):
		h.log.Info("resume rejected", "err", err)
		writeError(w, http.StatusUnprocessableEntity, "The resume file could not be read")
	case errors.Is(err, usecase.ErrNoSkillsFound):
		writeError(w, http.StatusUnprocessableEntity, "No skills were recognized in this resume")
	default:
		h.fail(w, err)
	}
}

// baseName drops any directory part a browser or client sent.
func baseName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		return name[i+1:]
	}
	return name
}
