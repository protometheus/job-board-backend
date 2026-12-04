// Package sqlite implements the usecase.Cache, usecase.PostingHistory and
// usecase.ResumeStore ports on SQLite (pure-Go driver, no cgo). All SQL in the
// service lives in this package and uses bound parameters only.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// DB is an open SQLite database holding the cache and the posting history.
type DB struct {
	db  *sql.DB
	now usecase.Clock
}

const schema = `
CREATE TABLE IF NOT EXISTS cache (
  key        TEXT PRIMARY KEY,
  value      TEXT    NOT NULL,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS cache_expires_at ON cache (expires_at);
CREATE TABLE IF NOT EXISTS posting_history (
  job_key    TEXT    NOT NULL,
  url        TEXT    NOT NULL,
  posted_at  INTEGER NOT NULL,
  first_seen INTEGER NOT NULL,
  PRIMARY KEY (job_key, url)
);
CREATE TABLE IF NOT EXISTS resume (
  id                  INTEGER PRIMARY KEY CHECK (id = 1),
  filename            TEXT    NOT NULL,
  uploaded_at         INTEGER NOT NULL,
  interpreter_version INTEGER NOT NULL,
  interpretation      TEXT    NOT NULL
);`

// Open opens (creating if needed) the database at path, or ":memory:" for tests.
// The file is created with mode 0600 and its directory with 0700.
func Open(path string, now usecase.Clock) (*DB, error) {
	if now == nil {
		now = time.Now
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("creating data dir: %w", err)
		}
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, fmt.Errorf("creating database file: %w", err)
		}
		f.Close()
		if err := os.Chmod(path, 0o600); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// One connection: SQLite serializes writers anyway, and ":memory:" is per-connection.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("creating schema: %w", err)
	}
	return &DB{db: db, now: now}, nil
}

// Close closes the database.
func (d *DB) Close() error { return d.db.Close() }

// Cache returns the cache view of the database.
func (d *DB) Cache() *Cache { return &Cache{d} }

// History returns the posting-history view of the database.
func (d *DB) History() *History { return &History{d} }

// Resumes returns the resume view of the database.
func (d *DB) Resumes() *Resumes { return &Resumes{d} }

// Cache implements usecase.Cache.
type Cache struct{ d *DB }

var _ usecase.Cache = (*Cache)(nil)

func (c *Cache) Get(ctx context.Context, key string, dst any) (time.Time, bool, error) {
	var value string
	var createdAt int64
	err := c.d.db.QueryRowContext(ctx, `SELECT value, created_at FROM cache WHERE key = ? AND expires_at > ?`,
		key, c.d.now().UnixMilli()).Scan(&value, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	if err := json.Unmarshal([]byte(value), dst); err != nil {
		return time.Time{}, false, fmt.Errorf("decoding cached %q: %w", key, err)
	}
	return time.UnixMilli(createdAt).UTC(), true, nil
}

func (c *Cache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	now := c.d.now().UnixMilli()
	_, err = c.d.db.ExecContext(ctx, `INSERT INTO cache (key, value, created_at, expires_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, created_at = excluded.created_at, expires_at = excluded.expires_at`,
		key, string(data), now, now+ttl.Milliseconds())
	return err
}

func (c *Cache) Clear(ctx context.Context) (int, error) {
	return rowsAffected(c.d.db.ExecContext(ctx, `DELETE FROM cache`))
}

func (c *Cache) PurgeExpired(ctx context.Context) (int, error) {
	return rowsAffected(c.d.db.ExecContext(ctx, `DELETE FROM cache WHERE expires_at <= ?`, c.d.now().UnixMilli()))
}

// History implements usecase.PostingHistory. Unlike the cache it is never
// cleared on startup or by Refresh; only old rows are purged.
type History struct{ d *DB }

var _ usecase.PostingHistory = (*History)(nil)

func (h *History) Record(ctx context.Context, postings []usecase.Posting) error {
	tx, err := h.d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after Commit
	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO posting_history (job_key, url, posted_at, first_seen) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	now := h.d.now().UnixMilli()
	for _, p := range postings {
		if _, err := stmt.ExecContext(ctx, p.Key, p.URL, p.PostedAt.UnixMilli(), now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (h *History) PostedTimes(ctx context.Context, key string) ([]time.Time, error) {
	rows, err := h.d.db.QueryContext(ctx, `SELECT posted_at FROM posting_history WHERE job_key = ?`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var ms int64
		if err := rows.Scan(&ms); err != nil {
			return nil, err
		}
		out = append(out, time.UnixMilli(ms).UTC())
	}
	return out, rows.Err()
}

func (h *History) PurgeOlderThan(ctx context.Context, cutoff time.Time) (int, error) {
	return rowsAffected(h.d.db.ExecContext(ctx, `DELETE FROM posting_history WHERE posted_at < ?`, cutoff.UnixMilli()))
}

// DB implements usecase.StorageStats for the status report.
var _ usecase.StorageStats = (*DB)(nil)

// Ping checks the database answers a query.
func (d *DB) Ping(ctx context.Context) error {
	var one int
	return d.db.QueryRowContext(ctx, `SELECT 1`).Scan(&one)
}

// CacheEntries counts unexpired cache entries.
func (d *DB) CacheEntries(ctx context.Context) (int, error) {
	var n int
	err := d.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cache WHERE expires_at > ?`, d.now().UnixMilli()).Scan(&n)
	return n, err
}

// HistoryPostings counts postings remembered for repost detection.
func (d *DB) HistoryPostings(ctx context.Context) (int, error) {
	var n int
	err := d.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM posting_history`).Scan(&n)
	return n, err
}

func rowsAffected(res sql.Result, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
