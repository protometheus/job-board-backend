package httpapi

import "github.com/protometheus/claude-poc-backend/internal/domain"

// ATS report DTOs. Contact values come only from the upload's transient view;
// a stored report says whether each field was found, never what it was.

type atsCheckDTO struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type atsSectionDTO struct {
	Name  string `json:"name"`
	Found bool   `json:"found"`
}

type atsFieldDTO struct {
	Label string `json:"label"`
	Found bool   `json:"found"`
	Value string `json:"value"` // "" except in the upload response
}

type atsStatsDTO struct {
	Words      int `json:"words"`
	Lines      int `json:"lines"`
	Bullets    int `json:"bullets"`
	DateRanges int `json:"dateRanges"`
	Quantified int `json:"quantified"`
	Pages      int `json:"pages"`
}

type atsDTO struct {
	Score    int             `json:"score"`
	Format   string          `json:"format"`
	Checks   []atsCheckDTO   `json:"checks"`
	Sections []atsSectionDTO `json:"sections"`
	Contact  []atsFieldDTO   `json:"contact"`
	Stats    atsStatsDTO     `json:"stats"`
}

func presentATS(r domain.ATSReport, view *domain.ATSView) atsDTO {
	dto := atsDTO{Score: r.Score, Format: r.Format, Checks: make([]atsCheckDTO, len(r.Checks)),
		Sections: make([]atsSectionDTO, len(r.Sections)), Contact: make([]atsFieldDTO, len(r.Contact)),
		Stats: atsStatsDTO(r.Stats)}
	for i, c := range r.Checks {
		dto.Checks[i] = atsCheckDTO(c)
	}
	for i, s := range r.Sections {
		dto.Sections[i] = atsSectionDTO(s)
	}
	for i, f := range r.Contact {
		dto.Contact[i] = atsFieldDTO{Label: f.Label, Found: f.Found}
		if view != nil {
			dto.Contact[i].Value = view.Contact[f.Label]
		}
	}
	return dto
}
