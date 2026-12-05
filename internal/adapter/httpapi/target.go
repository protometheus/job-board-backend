package httpapi

import "github.com/protometheus/claude-poc-backend/internal/domain"

// Target-role fit DTOs: how the resume compares with the job title given at upload.

type targetRequirementDTO struct {
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Met     bool     `json:"met"`
	Have    []string `json:"have"`
	Options []string `json:"options"`
}

type targetSuggestionDTO struct {
	Priority string `json:"priority"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

type targetDTO struct {
	Title        string                 `json:"title"`
	Recognized   bool                   `json:"recognized"`
	Roles        []string               `json:"roles"`
	Seniority    string                 `json:"seniority"`
	Score        int                    `json:"score"`
	Requirements []targetRequirementDTO `json:"requirements"`
	Suggestions  []targetSuggestionDTO  `json:"suggestions"`
}

// presentTarget returns nil when no job title was given.
func presentTarget(t *domain.TargetReport) *targetDTO {
	if t == nil {
		return nil
	}
	dto := &targetDTO{Title: t.Title, Recognized: t.Recognized, Roles: nonNil(t.Roles), Seniority: t.Seniority, Score: t.Score,
		Requirements: make([]targetRequirementDTO, len(t.Requirements)), Suggestions: make([]targetSuggestionDTO, len(t.Suggestions))}
	for i, r := range t.Requirements {
		dto.Requirements[i] = targetRequirementDTO{Label: r.Label, Kind: r.Kind, Met: r.Met, Have: nonNil(r.Have), Options: nonNil(r.Options)}
	}
	for i, s := range t.Suggestions {
		dto.Suggestions[i] = targetSuggestionDTO(s)
	}
	return dto
}
