package boards

import (
	"context"
	"regexp"
	"strings"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// Boards published as RSS feeds (filtered locally). A board may publish
// several feeds, e.g. one per category; each feed is one batch, read only
// when a search needs more results.

// rssBoard builds a feed-style provider over feedURLs, whose items are mapped by mapItem.
func rssBoard(board domain.Board, version int, feedURLs []string, mapItem func(rssItem) rawJob) *provider {
	return &provider{
		board: board, ttl: hour, version: version, serverSide: false,
		fetch: indexed(len(feedURLs), func(ctx context.Context, p *provider, _ string, i int) ([]domain.Job, error) {
			body, err := p.fetcher.Get(ctx, feedURLs[i], "application/rss+xml, application/xml, text/xml", defaultMaxBytes)
			if err != nil {
				return nil, err
			}
			items, err := parseRSS(body)
			if err != nil {
				return nil, err
			}
			return mapAll(p.board, items, mapItem), nil
		}),
	}
}

var (
	remoteWord = regexp.MustCompile(`(?i)\b(remote|work from home|wfh|distributed)\b`)
	hybridWord = regexp.MustCompile(`(?i)\bhybrid\b`)
	skillSplit = regexp.MustCompile(`,\s*|\s+and\s+`)
)

// workplaceFrom derives Remote / Hybrid / On-site from free text.
func workplaceFrom(texts ...string) string {
	text := strings.Join(texts, " ")
	switch {
	case hybridWord.MatchString(text):
		return "Hybrid"
	case remoteWord.MatchString(text):
		return "Remote"
	}
	return "On-site"
}

// weWorkRemotelyFeeds are its tech category feeds, largest first. Each holds
// that category's current jobs (hundreds for full-stack), unlike the general
// feed, which holds only the latest 100 across every category.
var weWorkRemotelyFeeds = []string{
	"https://weworkremotely.com/categories/remote-full-stack-programming-jobs.rss",
	"https://weworkremotely.com/categories/remote-devops-sysadmin-jobs.rss",
	"https://weworkremotely.com/categories/remote-front-end-programming-jobs.rss",
	"https://weworkremotely.com/categories/remote-back-end-programming-jobs.rss",
}

func weWorkRemotely() *provider {
	return rssBoard(domain.Board{ID: "weworkremotely", Name: "We Work Remotely", Homepage: "https://weworkremotely.com"},
		2, weWorkRemotelyFeeds, func(it rssItem) rawJob {
			// Titles look like "Company: Job Title".
			title, company := it.Title(), ""
			if i := strings.Index(title, ": "); i > 0 {
				title, company = title[i+2:], title[:i]
			}
			tags := []string{it.Category()}
			if skills := it.Skills(); skills != "" {
				tags = append(tags, skillSplit.Split(skills, -1)...)
			}
			return rawJob{ID: it.ID(), Title: title, Company: company, Location: it.Region(), WorkplaceType: "Remote",
				PostedAt: parseTime(it.PubDate()), Tags: tags, URL: it.Link(), Description: it.HTML()}
		})
}
