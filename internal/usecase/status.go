package usecase

import (
	"context"
	"log/slog"
	"time"
)

// StorageStats is what the status report needs from storage.
type StorageStats interface {
	Ping(ctx context.Context) error
	CacheEntries(ctx context.Context) (int, error)
	HistoryPostings(ctx context.Context) (int, error)
}

// Service states, from best to worst.
const (
	StateOK       = "ok"       // storage works and no board's last fetch failed
	StateDegraded = "degraded" // storage works, but some boards' last fetch failed
	StateDown     = "down"     // storage is unavailable; searches can't be served reliably
)

// StorageStatus summarizes the database.
type StorageStatus struct {
	OK              bool
	CacheEntries    int
	HistoryPostings int
}

// StatusReport is a point-in-time view of the service's health and activity.
type StatusReport struct {
	State     string
	Version   string
	StartedAt time.Time
	CheckedAt time.Time
	Storage   StorageStatus
	Searches  SearchActivity
	Boards    []BoardActivity
}

// Uptime is how long the service has been running.
func (r StatusReport) Uptime() time.Duration { return r.CheckedAt.Sub(r.StartedAt) }

// StatusService builds status reports.
type StatusService struct {
	search    *BoardSearch
	storage   StorageStats
	now       Clock
	startedAt time.Time
	version   string
	log       *slog.Logger
}

// StatusDeps are StatusService's dependencies.
type StatusDeps struct {
	Search    *BoardSearch
	Storage   StorageStats
	Now       Clock
	StartedAt time.Time
	Version   string // e.g. the Go version and VCS revision; supplied by the composition root
	Log       *slog.Logger
}

// NewStatusService builds the status use case.
func NewStatusService(d StatusDeps) *StatusService {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &StatusService{search: d.Search, storage: d.Storage, now: d.Now, startedAt: d.StartedAt, version: d.Version, log: d.Log}
}

// Status checks storage and summarizes board and search activity.
func (s *StatusService) Status(ctx context.Context) StatusReport {
	boards, searches := s.search.activity.snapshot()
	report := StatusReport{Version: s.version, StartedAt: s.startedAt, CheckedAt: s.now(), Searches: searches, Boards: boards}

	report.Storage = s.storageStatus(ctx)
	switch {
	case !report.Storage.OK:
		report.State = StateDown
	case anyFailing(boards):
		report.State = StateDegraded
	default:
		report.State = StateOK
	}
	return report
}

func (s *StatusService) storageStatus(ctx context.Context) StorageStatus {
	if err := s.storage.Ping(ctx); err != nil {
		s.log.Error("status: storage ping failed", "err", err)
		return StorageStatus{}
	}
	cache, err1 := s.storage.CacheEntries(ctx)
	history, err2 := s.storage.HistoryPostings(ctx)
	if err1 != nil || err2 != nil {
		s.log.Error("status: storage counts failed", "cacheErr", err1, "historyErr", err2)
		return StorageStatus{}
	}
	return StorageStatus{OK: true, CacheEntries: cache, HistoryPostings: history}
}

func anyFailing(boards []BoardActivity) bool {
	for _, b := range boards {
		if b.Failing() {
			return true
		}
	}
	return false
}
