package usecase

import (
	"context"
	"sync"
	"time"
)

// memoizer returns a cached value or computes it once, sharing one in-flight
// computation between concurrent callers for the same key. Failures are not cached.
type memoizer struct {
	cache    Cache
	mu       sync.Mutex
	inFlight map[string]*call
}

type call struct {
	done      chan struct{}
	createdAt time.Time
	err       error
}

func newMemoizer(cache Cache) *memoizer {
	return &memoizer{cache: cache, inFlight: map[string]*call{}}
}

// do fills dst from the cache, or runs compute (which must fill dst) and stores the result.
func (m *memoizer) do(ctx context.Context, key string, ttl time.Duration, dst any, now Clock,
	compute func(ctx context.Context) error) (createdAt time.Time, cached bool, err error) {

	if createdAt, ok, err := m.cache.Get(ctx, key, dst); err != nil {
		return time.Time{}, false, err
	} else if ok {
		return createdAt, true, nil
	}

	m.mu.Lock()
	if c, ok := m.inFlight[key]; ok {
		m.mu.Unlock()
		select {
		case <-c.done:
		case <-ctx.Done():
			return time.Time{}, false, ctx.Err()
		}
		if c.err != nil {
			return time.Time{}, false, c.err
		}
		// The first caller stored the value; read it back into this caller's dst.
		if createdAt, ok, err := m.cache.Get(ctx, key, dst); err != nil || ok {
			return createdAt, ok, err
		}
		// The value is gone (e.g. the cache was cleared meanwhile): fetch it ourselves
		// rather than returning "success" with an empty result.
		return m.do(ctx, key, ttl, dst, now, compute)
	}
	c := &call{done: make(chan struct{})}
	m.inFlight[key] = c
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		delete(m.inFlight, key)
		m.mu.Unlock()
		close(c.done)
	}()

	if c.err = compute(ctx); c.err != nil {
		return time.Time{}, false, c.err
	}
	c.createdAt = now()
	if c.err = m.cache.Set(ctx, key, dst, ttl); c.err != nil {
		return time.Time{}, false, c.err
	}
	return c.createdAt, false, nil
}

// forget drops in-flight bookkeeping (used when the cache is cleared).
func (m *memoizer) forget() {
	m.mu.Lock()
	m.inFlight = map[string]*call{}
	m.mu.Unlock()
}
