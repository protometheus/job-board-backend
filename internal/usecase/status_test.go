package usecase

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

type fakeStorage struct {
	pingErr        error
	cache, history int
}

func (f fakeStorage) Ping(context.Context) error                   { return f.pingErr }
func (f fakeStorage) CacheEntries(context.Context) (int, error)    { return f.cache, nil }
func (f fakeStorage) HistoryPostings(context.Context) (int, error) { return f.history, nil }

func newStatus(search *BoardSearch, storage StorageStats) *StatusService {
	return NewStatusService(StatusDeps{Search: search, Storage: storage, Now: func() time.Time { return now },
		StartedAt: now.Add(-90 * time.Second), Version: "go-test"})
}

func board(r StatusReport, id string) BoardActivity {
	for _, b := range r.Boards {
		if b.Board.ID == id {
			return b
		}
	}
	return BoardActivity{}
}

func TestStatusTracksFetchesAndSearches(t *testing.T) {
	ok := &fakeSource{id: "ok", jobs: []domain.Job{mkJob("ok", 1, nil), mkJob("ok", 2, nil)}}
	bad := &fakeSource{id: "bad", err: fmt.Errorf("HTTP 404 from bad.example")}
	idle := &fakeSource{id: "idle"}
	s := newSearch(nil, ok, bad, idle)
	ctx := context.Background()

	_, _ = s.Search(ctx, SearchParams{Sources: []string{"ok", "bad"}, MaxAge: "any"})
	_, _ = s.Search(ctx, SearchParams{Sources: []string{"ok", "bad"}, MaxAge: "any"}) // cached search

	r := newStatus(s, fakeStorage{cache: 3, history: 7}).Status(ctx)
	if r.State != StateDegraded {
		t.Errorf("state = %s, want degraded (a board's last fetch failed)", r.State)
	}
	if r.Uptime() != 90*time.Second || r.Version != "go-test" {
		t.Errorf("uptime %v version %q", r.Uptime(), r.Version)
	}
	if !r.Storage.OK || r.Storage.CacheEntries != 3 || r.Storage.HistoryPostings != 7 {
		t.Errorf("storage = %+v", r.Storage)
	}
	if r.Searches.Total != 2 || r.Searches.Cached != 1 || !r.Searches.LastAt.Equal(now) {
		t.Errorf("searches = %+v", r.Searches)
	}
	if b := board(r, "ok"); b.Fetches != 1 || b.LastJobCount != 2 || b.Failing() || !b.LastSuccessAt.Equal(now) {
		t.Errorf("ok board = %+v (cache hits must not count as fetches)", b)
	}
	if b := board(r, "bad"); b.Fetches != 1 || b.Failures != 1 || b.LastError != "HTTP 404" {
		t.Errorf("bad board = %+v", b)
	}
	if b := board(r, "idle"); b.Fetches != 0 || !b.LastFetchAt.IsZero() {
		t.Errorf("idle board = %+v", b)
	}
	if len(r.Boards) != 3 || r.Boards[0].Board.ID != "ok" {
		t.Errorf("boards should keep display order: %+v", r.Boards)
	}
}

func TestStatusStates(t *testing.T) {
	ok := &fakeSource{id: "ok", jobs: []domain.Job{mkJob("ok", 1, nil)}}
	s := newSearch(nil, ok)
	if r := newStatus(s, fakeStorage{}).Status(context.Background()); r.State != StateOK {
		t.Errorf("fresh service = %s, want ok", r.State)
	}
	if r := newStatus(s, fakeStorage{pingErr: errors.New("disk I/O error")}).Status(context.Background()); r.State != StateDown || r.Storage.OK {
		t.Errorf("broken storage = %s %+v, want down", r.State, r.Storage)
	}
}

func TestBoardRecoversAfterSuccessfulFetch(t *testing.T) {
	src := &fakeSource{id: "a", err: errors.New("connection refused")}
	s := newSearch(nil, src)
	ctx := context.Background()
	_, _ = s.Search(ctx, SearchParams{Sources: []string{"a"}, MaxAge: "any"})
	src.err, src.jobs = nil, []domain.Job{mkJob("a", 1, nil)}
	_, _ = s.ClearCache(ctx)
	_, _ = s.Search(ctx, SearchParams{Sources: []string{"a"}, MaxAge: "any"})
	b := board(newStatus(s, fakeStorage{}).Status(ctx), "a")
	if b.Failing() || b.Failures != 1 || b.Fetches != 2 {
		t.Errorf("board = %+v, want recovered with 1 past failure", b)
	}
}

func TestDescribeFetchErrorIsGeneric(t *testing.T) {
	cases := map[error]string{
		fmt.Errorf("HTTP 503 from x.example"):                          "HTTP 503",
		fmt.Errorf("get: %w", context.DeadlineExceeded):                "Timed out",
		errors.New("response from x.example too large"):                "Response too large",
		errors.New("decoding https://x.example/api?q=secret: bad"):     "Unreadable response",
		errors.New("dial tcp 10.0.0.1:443: connect: no route to host"): "Network error",
	}
	for err, want := range cases {
		if got := describeFetchError(err); got != want {
			t.Errorf("describeFetchError(%q) = %q, want %q", err, got, want)
		}
	}
}
