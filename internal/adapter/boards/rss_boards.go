package boards

import (
	"context"
	"regexp"
	"strings"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// Boards published as RSS feeds of their latest jobs (filtered locally).
// Most feeds have no structured location, so US eligibility comes from the
// title or from an explicit phrase in the description (domain.InferUSLocation);
// jobs without one are excluded later, never guessed.

// rssBoard builds a feed-style provider whose items are mapped by mapItem.
func rssBoard(board domain.Board, feedURL string, mapItem func(rssItem) rawJob) *provider {
	return &provider{
		board: board, ttl: hour, version: 1, serverSide: false,
		fetch: func(ctx context.Context, p *provider, _ string) ([]domain.Job, error) {
			body, err := p.fetcher.Get(ctx, feedURL, "application/rss+xml, application/xml, text/xml", defaultMaxBytes)
			if err != nil {
				return nil, err
			}
			items, err := parseRSS(body)
			if err != nil {
				return nil, err
			}
			return mapAll(p.board, items, mapItem), nil
		},
	}
}

var (
	parenRe       = regexp.MustCompile(`\(([^()]{2,60})\)`)
	workplaceWord = regexp.MustCompile(`(?i)\b(remote|hybrid|on-?site)\b[,\s]*`)
	remoteWord    = regexp.MustCompile(`(?i)\b(remote|work from home|wfh|distributed)\b`)
	hybridWord    = regexp.MustCompile(`(?i)\bhybrid\b`)
	brTag         = regexp.MustCompile(`(?i)<br\s*/?>`)
	skillSplit    = regexp.MustCompile(`,\s*|\s+and\s+`)
	dribbbleTitle = regexp.MustCompile(`(?i)^(.*?) is hiring for a position of (.*) in (.*)$`)
	startsRemote  = regexp.MustCompile(`(?i)^remote\b`)
)

// splitRoleAtCompany: "Senior Engineer at Acme" → ("Senior Engineer", "Acme").
func splitRoleAtCompany(title string) (role, company string) {
	t := cleanText(title, 300)
	if i := strings.LastIndex(t, " at "); i > 0 {
		return t[:i], t[i+4:]
	}
	return t, ""
}

// parenthetical returns the text in a title's last parentheses.
func parenthetical(text string) string {
	all := parenRe.FindAllStringSubmatch(text, -1)
	if len(all) == 0 {
		return ""
	}
	return strings.TrimSpace(all[len(all)-1][1])
}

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

// locationFrom uses the title's parentheses if they name a place, else the description.
func locationFrom(title, html string) string {
	if paren := strings.TrimSpace(workplaceWord.ReplaceAllString(parenthetical(title), "")); paren != "" {
		return paren
	}
	return domain.InferUSLocation(cleanText(html, 4000))
}

func weWorkRemotely() *provider {
	return rssBoard(domain.Board{ID: "weworkremotely", Name: "We Work Remotely", Homepage: "https://weworkremotely.com"},
		"https://weworkremotely.com/remote-jobs.rss", func(it rssItem) rawJob {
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

func jobspresso() *provider {
	return rssBoard(domain.Board{ID: "jobspresso", Name: "Jobspresso", Homepage: "https://jobspresso.co"},
		"https://jobspresso.co/feed/?post_type=job_listing", func(it rssItem) rawJob {
			// dc:creator holds "Company<br>⚲ Location".
			parts := brTag.Split(it.Creator(), 2)
			place := ""
			if len(parts) > 1 {
				place = strings.TrimSpace(strings.TrimPrefix(cleanText(parts[1], 200), "⚲"))
			}
			return rawJob{ID: it.ID(), Title: it.Title(), Company: parts[0], Location: place, WorkplaceType: "Remote",
				PostedAt: parseTime(it.PubDate()), URL: it.Link(), Description: it.HTML()}
		})
}

// roleAtCompanyBoard: titles read "Role at Company" and every job is remote.
func roleAtCompanyBoard(board domain.Board, feedURL string) *provider {
	return rssBoard(board, feedURL, func(it rssItem) rawJob {
		role, company := splitRoleAtCompany(it.Title())
		if company == "" {
			company = it.Creator()
		}
		return rawJob{ID: it.ID(), Title: role, Company: company, Location: locationFrom(role, it.HTML()),
			WorkplaceType: "Remote", PostedAt: parseTime(it.PubDate()), URL: it.Link(), Description: it.HTML()}
	})
}

func realWorkFromAnywhere() *provider {
	return roleAtCompanyBoard(domain.Board{ID: "realworkfromanywhere", Name: "Real Work From Anywhere",
		Homepage: "https://www.realworkfromanywhere.com"}, "https://www.realworkfromanywhere.com/rss.xml")
}

func remoteFirstJobs() *provider {
	return roleAtCompanyBoard(domain.Board{ID: "remotefirstjobs", Name: "Remote First Jobs",
		Homepage: "https://remotefirstjobs.com"}, "https://remotefirstjobs.com/rss/jobs.rss")
}

func noDesk() *provider {
	return roleAtCompanyBoard(domain.Board{ID: "nodesk", Name: "NoDesk", Homepage: "https://nodesk.co"},
		"https://nodesk.co/remote-jobs/index.xml")
}

func remoteWoman() *provider {
	// dc:creator is the poster's username, not the company, so company stays blank.
	return rssBoard(domain.Board{ID: "remotewoman", Name: "Remote Woman", Homepage: "https://remotewoman.com"},
		"https://remotewoman.com/feed/?post_type=job_listing", func(it rssItem) rawJob {
			return rawJob{ID: it.ID(), Title: it.Title(), Location: locationFrom(it.Title(), it.HTML()),
				WorkplaceType: "Remote", PostedAt: parseTime(it.PubDate()), URL: it.Link(), Description: it.HTML()}
		})
}

func laraJobs() *provider {
	return rssBoard(domain.Board{ID: "larajobs", Name: "LaraJobs", Homepage: "https://larajobs.com"},
		"https://larajobs.com/feed", func(it rssItem) rawJob {
			tags := []string{"Laravel"}
			for _, t := range strings.Split(it.JobTags(), ",") {
				if t = strings.TrimSpace(t); t != "" {
					tags = append(tags, t)
				}
			}
			return rawJob{ID: it.ID(), Title: it.Title(), Company: it.Company(), Location: it.Location(),
				WorkplaceType: workplaceFrom(it.Location(), it.Title()), PostedAt: parseTime(it.PubDate()),
				Salary: it.Salary(), Tags: tags, URL: it.Link(), Description: it.HTML()}
		})
}

func cryptocurrencyJobs() *provider {
	return rssBoard(domain.Board{ID: "cryptocurrencyjobs", Name: "Cryptocurrency Jobs", Homepage: "https://cryptocurrencyjobs.co"},
		"https://cryptocurrencyjobs.co/index.xml", func(it rssItem) rawJob {
			role, company := splitRoleAtCompany(it.Title())
			return rawJob{ID: it.ID(), Title: role, Company: company, Location: locationFrom(role, it.HTML()),
				WorkplaceType: workplaceFrom(parenthetical(role), cleanText(it.HTML(), 600)),
				PostedAt:      parseTime(it.PubDate()), Tags: []string{"Crypto"}, URL: it.Link(), Description: it.HTML()}
		})
}

func dribbble() *provider {
	return rssBoard(domain.Board{ID: "dribbble", Name: "Dribbble Jobs", Homepage: "https://dribbble.com/jobs"},
		"https://dribbble.com/jobs.rss", func(it rssItem) rawJob {
			// Titles read "Company is hiring for a position of Role in Location".
			t := cleanText(it.Title(), 300)
			company, role, place := it.Creator(), t, ""
			if m := dribbbleTitle.FindStringSubmatch(t); m != nil {
				company, role, place = m[1], m[2], m[3]
			}
			location, workplace := place, workplaceFrom(cleanText(it.HTML(), 600))
			if startsRemote.MatchString(place) {
				workplace = "Remote"
				if inferred := domain.InferUSLocation(cleanText(it.HTML(), 4000)); inferred != "" {
					location = inferred
				}
			}
			return rawJob{ID: it.ID(), Title: role, Company: company, Location: location, WorkplaceType: workplace,
				PostedAt: parseTime(it.PubDate()), Tags: []string{"Design"}, URL: it.Link(), Description: it.HTML()}
		})
}
