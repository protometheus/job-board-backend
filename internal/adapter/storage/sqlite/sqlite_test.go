package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock                   { return &clock{t: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)} }
func openMem(t *testing.T, c *clock) *DB {
	t.Helper()
	db, err := Open(":memory:", c.now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestCacheExpiryAndClear(t *testing.T) {
	ctx, c := context.Background(), newClock()
	cache := openMem(t, c).Cache()

	if err := cache.Set(ctx, "k", map[string]int{"n": 1}, time.Second); err != nil {
		t.Fatal(err)
	}
	var got map[string]int
	if _, ok, _ := cache.Get(ctx, "k", &got); !ok || got["n"] != 1 {
		t.Fatalf("Get = %v %v", got, ok)
	}
	c.advance(2 * time.Second)
	if _, ok, _ := cache.Get(ctx, "k", &got); ok {
		t.Error("expired entries must not be returned")
	}
	if n, _ := cache.PurgeExpired(ctx); n != 1 {
		t.Errorf("PurgeExpired = %d", n)
	}
	_ = cache.Set(ctx, "a", 1, time.Hour)
	_ = cache.Set(ctx, "b", 2, time.Hour)
	if n, _ := cache.Clear(ctx); n != 2 {
		t.Errorf("Clear = %d", n)
	}
}

func TestKeysAreBoundParameters(t *testing.T) {
	ctx := context.Background()
	cache := openMem(t, newClock()).Cache()
	evil := "x'); DROP TABLE cache; --"
	_ = cache.Set(ctx, evil, true, time.Hour)
	var v bool
	if _, ok, err := cache.Get(ctx, evil, &v); err != nil || !ok || !v {
		t.Fatalf("Get(evil) = %v %v %v", v, ok, err)
	}
	if err := cache.Set(ctx, "other", 1, time.Hour); err != nil {
		t.Error("table must still exist")
	}
}

func TestHistoryRecordsDedupesAndPurges(t *testing.T) {
	ctx, c := context.Background(), newClock()
	h := openMem(t, c).History()
	day := 24 * time.Hour
	err := h.Record(ctx, []usecase.Posting{
		{Key: "k", URL: "https://a.example/1", PostedAt: c.t.Add(-40 * day)},
		{Key: "k", URL: "https://a.example/1", PostedAt: c.t.Add(-40 * day)}, // duplicate ignored
		{Key: "k", URL: "https://a.example/2", PostedAt: c.t.Add(-5 * day)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if times, _ := h.PostedTimes(ctx, "k"); len(times) != 2 {
		t.Errorf("PostedTimes = %v", times)
	}
	if n, _ := h.PurgeOlderThan(ctx, c.t.Add(-30*day)); n != 1 {
		t.Errorf("PurgeOlderThan = %d", n)
	}
	if times, _ := h.PostedTimes(ctx, "missing"); len(times) != 0 {
		t.Error("unknown keys have no history")
	}
}

func TestStorageStats(t *testing.T) {
	ctx, c := context.Background(), newClock()
	db := openMem(t, c)
	if err := db.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	_ = db.Cache().Set(ctx, "live", 1, time.Hour)
	_ = db.Cache().Set(ctx, "expired", 1, time.Second)
	c.advance(2 * time.Second)
	_ = db.History().Record(ctx, []usecase.Posting{{Key: "k", URL: "https://a.example/1", PostedAt: c.t}})
	if n, _ := db.CacheEntries(ctx); n != 1 {
		t.Errorf("CacheEntries = %d, want 1 (expired entries excluded)", n)
	}
	if n, _ := db.HistoryPostings(ctx); n != 1 {
		t.Errorf("HistoryPostings = %d", n)
	}
	db.Close()
	if err := db.Ping(ctx); err == nil {
		t.Error("Ping on a closed database should fail")
	}
}

func TestFileIsCreatedPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "cache.db")
	db, err := Open(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("file mode = %o, want 600", perm)
	}
}
