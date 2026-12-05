package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

func registerSkillRoutes(mux *http.ServeMux, h *handler) {
	mux.HandleFunc("GET /api/skills", h.listSkills)
	mux.HandleFunc("PUT /api/resume/skills", h.editSkills)
}

// listSkills: GET /api/skills, the catalog a resume's skills can be corrected with.
func (h *handler) listSkills(w http.ResponseWriter, _ *http.Request) {
	all := domain.CatalogSkills()
	out := make([]skillDTO, len(all))
	for i, s := range all {
		out[i] = skillDTO{Name: s.Name, Category: s.Category}
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": out, "categories": domain.SkillCategories})
}

// editSkills: PUT /api/resume/skills with JSON {add, remove} (catalog names).
func (h *handler) editSkills(w http.ResponseWriter, r *http.Request) {
	body, ok := readJSONBody(w, r, maxBodyBytes)
	if !ok {
		return
	}
	var req struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	if len(req.Add) > domain.MaxSkillEdits || len(req.Remove) > domain.MaxSkillEdits {
		writeError(w, http.StatusBadRequest, "add and remove may each list at most 50 skills")
		return
	}
	saved, found, err := h.resumes.EditSkills(r.Context(), req.Add, req.Remove)
	switch {
	case errors.Is(err, usecase.ErrUnknownSkill):
		writeError(w, http.StatusBadRequest, "add and remove must name skills from GET /api/skills")
	case errors.Is(err, usecase.ErrNoSkillsLeft):
		writeError(w, http.StatusBadRequest, "A resume needs at least one skill")
	case err != nil:
		h.fail(w, err)
	case !found:
		writeError(w, http.StatusNotFound, "No resume uploaded")
	default:
		writeJSON(w, http.StatusOK, presentResume(saved, nil))
	}
}
