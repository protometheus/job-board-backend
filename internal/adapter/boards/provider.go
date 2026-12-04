package boards

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

const hour = time.Hour

// provider implements usecase.JobSource for one board.
type provider struct {
	board      domain.Board
	ttl        time.Duration
	version    int  // bump when the query or mapping changes
	serverSide bool // false for feed-style boards whose response ignores keywords
	fetcher    Fetcher
	fetch      batchFunc
}

// batchFunc fetches the batch at cursor ("" = the first one).
type batchFunc func(ctx context.Context, p *provider, keywords, cursor string) (usecase.Batch, error)

var _ usecase.JobSource = (*provider)(nil)

func (p *provider) Board() domain.Board      { return p.board }
func (p *provider) TTL() time.Duration       { return p.ttl }
func (p *provider) CacheVersion() int        { return p.version }
func (p *provider) SearchesServerSide() bool { return p.serverSide }

func (p *provider) FetchBatch(ctx context.Context, keywords, cursor string) (usecase.Batch, error) {
	return p.fetch(ctx, p, keywords, cursor)
}

// single is a board with one batch: one request returns all of its jobs.
func single(fetch func(ctx context.Context, p *provider, keywords string) ([]domain.Job, error)) batchFunc {
	return func(ctx context.Context, p *provider, keywords, cursor string) (usecase.Batch, error) {
		if cursor != "" {
			return usecase.Batch{}, fmt.Errorf("%s has a single batch, got cursor %q", p.board.ID, cursor)
		}
		jobs, err := fetch(ctx, p, keywords)
		return usecase.Batch{Jobs: jobs}, err
	}
}

// indexed is a board with n fixed parts (e.g. category feeds); batch i reads part i.
func indexed(n int, fetch func(ctx context.Context, p *provider, keywords string, i int) ([]domain.Job, error)) batchFunc {
	return paged(0, func(ctx context.Context, p *provider, keywords string, i int) ([]domain.Job, bool, error) {
		if i >= n {
			return nil, false, fmt.Errorf("%s has %d parts, got %d", p.board.ID, n, i)
		}
		jobs, err := fetch(ctx, p, keywords, i)
		return jobs, i+1 < n, err
	})
}

// paged is a board read page by page from page first; fetch reports whether
// a next page exists. The cursor is the page number.
func paged(first int, fetch func(ctx context.Context, p *provider, keywords string, page int) ([]domain.Job, bool, error)) batchFunc {
	return func(ctx context.Context, p *provider, keywords, cursor string) (usecase.Batch, error) {
		page := first
		if cursor != "" {
			n, err := strconv.Atoi(cursor)
			if err != nil || n < first {
				return usecase.Batch{}, fmt.Errorf("%s: bad cursor %q", p.board.ID, cursor)
			}
			page = n
		}
		jobs, more, err := fetch(ctx, p, keywords, page)
		if err != nil {
			return usecase.Batch{}, err
		}
		batch := usecase.Batch{Jobs: jobs}
		if more {
			batch.Next = strconv.Itoa(page + 1)
		}
		return batch, nil
	}
}

// All returns the boards in display order, all using fetcher for network access.
//
// A board is listed only if it is public (no key or account), reputable and
// safe (official JSON API or RSS feed, no scraping), and regularly yields at
// least 10 US-eligible, remote, tech jobs with descriptions. To add one: write
// a constructor (JSON API in api_boards.go, RSS in rss_boards.go), list it
// here, add its host to AllowedHosts and add a fixture test.
func All(fetcher Fetcher) []usecase.JobSource {
	list := []*provider{remoteOK(), himalayas(), jobicy(), weWorkRemotely(), hackerNews()}
	out := make([]usecase.JobSource, len(list))
	for i, p := range list {
		p.fetcher = fetcher
		out[i] = p
	}
	return out
}

// flexList accepts a JSON array of strings, a comma-separated string, or null.
type flexList []string

func (f *flexList) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*f = nil
		return nil
	}
	if strings.HasPrefix(s, "[") {
		var arr []flexString
		if err := json.Unmarshal(b, &arr); err != nil {
			return err
		}
		*f = strs(arr)
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		return err
	}
	*f = nil
	for _, part := range strings.Split(str, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*f = append(*f, part)
		}
	}
	return nil
}
