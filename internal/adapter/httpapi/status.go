package httpapi

import (
	"context"
	"math"
	"net/http"

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// StatusReporter is what the HTTP layer needs from the status use case.
type StatusReporter interface {
	Status(ctx context.Context) usecase.StatusReport
}

type boardStatusDTO struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Homepage      string `json:"homepage"`
	State         string `json:"state"` // "ok", "failing" or "idle" (not fetched since start)
	Fetches       int    `json:"fetches"`
	Failures      int    `json:"failures"`
	LastFetchAt   string `json:"lastFetchAt"`
	LastSuccessAt string `json:"lastSuccessAt"`
	LastJobCount  int    `json:"lastJobCount"`
	LastError     string `json:"lastError,omitempty"`
}

type statusDTO struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	StartedAt     string `json:"startedAt"`
	CheckedAt     string `json:"checkedAt"`
	UptimeSeconds int64  `json:"uptimeSeconds"`
	Storage       struct {
		OK              bool `json:"ok"`
		CacheEntries    int  `json:"cacheEntries"`
		HistoryPostings int  `json:"historyPostings"`
	} `json:"storage"`
	Searches struct {
		Total  int    `json:"total"`
		Cached int    `json:"cached"`
		LastAt string `json:"lastAt"`
	} `json:"searches"`
	Summary struct {
		Healthy int `json:"healthy"`
		Failing int `json:"failing"`
		Idle    int `json:"idle"`
	} `json:"summary"`
	Boards []boardStatusDTO `json:"boards"`
}

func presentStatus(r usecase.StatusReport) statusDTO {
	var dto statusDTO
	dto.Status, dto.Version = r.State, r.Version
	dto.StartedAt, dto.CheckedAt = isoTime(r.StartedAt), isoTime(r.CheckedAt)
	dto.UptimeSeconds = int64(math.Max(0, r.Uptime().Seconds()))
	dto.Storage.OK, dto.Storage.CacheEntries, dto.Storage.HistoryPostings = r.Storage.OK, r.Storage.CacheEntries, r.Storage.HistoryPostings
	dto.Searches.Total, dto.Searches.Cached, dto.Searches.LastAt = r.Searches.Total, r.Searches.Cached, isoTime(r.Searches.LastAt)

	dto.Boards = make([]boardStatusDTO, len(r.Boards))
	for i, b := range r.Boards {
		state := "ok"
		switch {
		case b.Fetches == 0:
			state = "idle"
			dto.Summary.Idle++
		case b.Failing():
			state = "failing"
			dto.Summary.Failing++
		default:
			dto.Summary.Healthy++
		}
		dto.Boards[i] = boardStatusDTO{ID: b.Board.ID, Name: b.Board.Name, Homepage: b.Board.Homepage, State: state,
			Fetches: b.Fetches, Failures: b.Failures, LastFetchAt: isoTime(b.LastFetchAt),
			LastSuccessAt: isoTime(b.LastSuccessAt), LastJobCount: b.LastJobCount, LastError: b.LastError}
	}
	return dto
}

// status: GET /api/status. 200 when ok or degraded, 503 when down, so simple
// monitors can use the status code alone.
func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	report := h.statusReporter.Status(r.Context())
	code := http.StatusOK
	if report.State == usecase.StateDown {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, presentStatus(report))
}
