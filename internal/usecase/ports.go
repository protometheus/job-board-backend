// Package usecase holds the application's use cases: searching job boards
// and managing the result cache. It depends only on the domain package and on
// the interfaces (ports) declared here; adapters implement those ports.
package usecase

import (
	"context"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// JobSource is one job board. Adapters fetch, sanitize and normalize the
// board's data into domain.Jobs; they make no filtering decisions.
type JobSource interface {
	Board() domain.Board
	// TTL is how long a fetched response may be reused (respects the board's rate expectations).
	TTL() time.Duration
	// CacheVersion changes whenever the source's query or mapping changes.
	CacheVersion() int
	// SearchesServerSide is false for feed-style boards whose response ignores keywords.
	SearchesServerSide() bool
	// FetchBatch fetches one batch of jobs. The first batch has cursor "";
	// each later one passes the previous Batch.Next.
	FetchBatch(ctx context.Context, keywords, cursor string) (Batch, error)
}

// Batch is one batch of a board's jobs. Next is the cursor of the following
// batch, or "" when the board has no more. Boards are read a batch at a time,
// only when a search needs more results.
type Batch struct {
	Jobs []domain.Job `json:"jobs"`
	Next string       `json:"next"`
}

// Cache stores JSON-serializable values with an expiry.
type Cache interface {
	// Get decodes the value for key into dst. ok is false when missing or expired.
	Get(ctx context.Context, key string, dst any) (createdAt time.Time, ok bool, err error)
	Set(ctx context.Context, key string, value any, ttl time.Duration) error
	Clear(ctx context.Context) (int, error)
	PurgeExpired(ctx context.Context) (int, error)
}

// Posting is one sighting of a job posting, used for repost detection.
type Posting struct {
	Key      string
	URL      string
	PostedAt time.Time
}

// PostingHistory persists postings across restarts (unlike the cache).
type PostingHistory interface {
	Record(ctx context.Context, postings []Posting) error
	PostedTimes(ctx context.Context, key string) ([]time.Time, error)
	PurgeOlderThan(ctx context.Context, cutoff time.Time) (int, error)
}

// Clock returns the current time; injected so tests are deterministic.
type Clock func() time.Time
