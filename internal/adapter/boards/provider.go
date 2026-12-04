package boards

import (
	"context"
	"encoding/json"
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
	fetch      func(ctx context.Context, p *provider, keywords string) ([]domain.Job, error)
}

var _ usecase.JobSource = (*provider)(nil)

func (p *provider) Board() domain.Board      { return p.board }
func (p *provider) TTL() time.Duration       { return p.ttl }
func (p *provider) CacheVersion() int        { return p.version }
func (p *provider) SearchesServerSide() bool { return p.serverSide }

func (p *provider) FetchJobs(ctx context.Context, keywords string) ([]domain.Job, error) {
	return p.fetch(ctx, p, keywords)
}

// All returns the 15 boards in display order, all using fetcher for network access.
//
// To add a board: write a constructor (JSON API in api_boards.go, RSS in
// rss_boards.go), list it here, add its host to AllowedHosts and add a
// fixture test.
func All(fetcher Fetcher) []usecase.JobSource {
	list := []*provider{
		remotive(), remoteOK(), himalayas(), jobicy(), weWorkRemotely(), workingNomads(), jobspresso(),
		hackerNews(), realWorkFromAnywhere(), remoteFirstJobs(), noDesk(), remoteWoman(), laraJobs(),
		cryptocurrencyJobs(), dribbble(),
	}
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
