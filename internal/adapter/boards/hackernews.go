package boards

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// Hacker News "Ask HN: Who is hiring?" (monthly thread) via the public Algolia
// HN API. Each top-level comment is a job post whose first line is
// conventionally "Company | Role | Location | REMOTE/ONSITE | …".

const hnAPI = "https://hn.algolia.com/api/v1"

var (
	locationHint = regexp.MustCompile(`(?i)\b(remote|onsite|on-site|hybrid|in[- ]office|usa?|united states|europe|worldwide|anywhere|timezone|[A-Z][a-z]+,\s*[A-Z]{2})\b`)
	roleHint     = regexp.MustCompile(`(?i)\b(engineer|developer|scientist|designer|manager|lead|head|architect|analyst|researcher|sre|devops|founding|intern|cto|vp)\b`)
	noiseHint    = regexp.MustCompile(`(?i)\b(full[- ]?time|part[- ]?time|contract|visa|equity|salary|series [a-e]|yc [swf]\d+)|https?:|[$€£]`)
	companySufx  = regexp.MustCompile(`(?i)\s*\((yc|series)[^)]*\)\s*$`)
	firstPara    = regexp.MustCompile(`(?i)<p>`)
)

// hiringLine is the parsed first line of a Who-is-hiring post.
type hiringLine struct {
	Company, Title, Location, WorkplaceType string
}

// parseHiringLine parses "A | B | C"; ok is false when the line has no pipes.
func parseHiringLine(line string) (h hiringLine, ok bool) {
	var parts []string
	for _, p := range strings.Split(cleanText(line, 400), "|") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) < 2 {
		return hiringLine{}, false
	}
	rest := parts[1:]
	isLocation := map[string]bool{}
	var locations, roles []string
	for _, p := range rest {
		if locationHint.MatchString(p) && !roleHint.MatchString(p) {
			locations = append(locations, p)
			isLocation[p] = true
		}
	}
	for _, p := range rest {
		if roleHint.MatchString(p) && !noiseHint.MatchString(p) && !isLocation[p] {
			roles = append(roles, p)
		}
	}
	h.Company = companySufx.ReplaceAllString(parts[0], "")
	h.Location = strings.Join(locations, ", ")
	if len(roles) > 0 {
		h.Title = roles[0]
	} else {
		for _, p := range rest {
			if !isLocation[p] && !noiseHint.MatchString(p) {
				h.Title = p
				break
			}
		}
	}
	h.WorkplaceType = workplaceFrom(h.Location)
	return h, true
}

type hnComment struct {
	ID        flexString `json:"id"`
	CreatedAt flexTime   `json:"created_at"`
	Text      string     `json:"text"`
}

func hackerNews() *provider {
	return &provider{
		board: domain.Board{ID: "hackernews", Name: "HN: Who is hiring?", Homepage: "https://news.ycombinator.com"},
		ttl:   6 * hour, version: 2, serverSide: false, // the thread changes slowly
		fetch: single(func(ctx context.Context, p *provider, _ string) ([]domain.Job, error) {
			var search struct {
				Hits []struct {
					Title    string `json:"title"`
					ObjectID string `json:"objectID"`
				} `json:"hits"`
			}
			if err := getJSON(ctx, p.fetcher, hnAPI+"/search_by_date?tags=story,author_whoishiring&hitsPerPage=5", defaultMaxBytes, &search); err != nil {
				return nil, err
			}
			storyID := ""
			for _, h := range search.Hits {
				if strings.Contains(strings.ToLower(h.Title), "who is hiring") {
					storyID = h.ObjectID
					break
				}
			}
			if storyID == "" {
				return nil, nil
			}
			var thread struct {
				Children []hnComment `json:"children"`
			}
			if err := getJSON(ctx, p.fetcher, hnAPI+"/items/"+url.PathEscape(storyID), 4<<20, &thread); err != nil {
				return nil, err
			}
			return mapAll(p.board, thread.Children, func(c hnComment) rawJob {
				h, _ := parseHiringLine(firstPara.Split(c.Text, 2)[0])
				return rawJob{ID: string(c.ID), Title: h.Title, Company: h.Company, Location: h.Location,
					WorkplaceType: h.WorkplaceType, PostedAt: c.CreatedAt.Time(), Tags: []string{"Hacker News"},
					URL: "https://news.ycombinator.com/item?id=" + url.QueryEscape(string(c.ID)), Description: c.Text}
			}), nil
		}),
	}
}
