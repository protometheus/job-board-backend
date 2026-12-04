package boards

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

// Boards with JSON APIs.
//
// Terms honored: Remotive, Remote OK and Jobicy require crediting the board
// and linking to the original posting; Remotive asks for ≤4 requests/day
// (hence its 12 h TTL); Remote OK's logo is trademarked (never used).

type remotiveJob struct {
	ID          flexString   `json:"id"`
	URL         string       `json:"url"`
	Title       string       `json:"title"`
	Company     string       `json:"company_name"`
	Location    string       `json:"candidate_required_location"`
	Published   flexTime     `json:"publication_date"`
	Salary      string       `json:"salary"`
	Tags        []flexString `json:"tags"`
	Description string       `json:"description"`
}

func remotive() *provider {
	return &provider{
		board: domain.Board{ID: "remotive", Name: "Remotive", Homepage: "https://remotive.com"},
		ttl:   12 * hour, version: 1, serverSide: true,
		fetch: func(ctx context.Context, p *provider, keywords string) ([]domain.Job, error) {
			u := "https://remotive.com/api/remote-jobs"
			if keywords != "" {
				u += "?search=" + url.QueryEscape(keywords)
			}
			var body struct {
				Jobs []remotiveJob `json:"jobs"`
			}
			if err := getJSON(ctx, p.fetcher, u, defaultMaxBytes, &body); err != nil {
				return nil, err
			}
			return mapAll(p.board, body.Jobs, func(j remotiveJob) rawJob {
				return rawJob{ID: string(j.ID), Title: j.Title, Company: j.Company, Location: j.Location,
					WorkplaceType: "Remote", PostedAt: j.Published.Time(), Salary: j.Salary, Tags: strs(j.Tags),
					URL: j.URL, Description: j.Description}
			}), nil
		},
	}
}

type remoteOKJob struct {
	ID          flexString   `json:"id"`
	Position    string       `json:"position"`
	Company     string       `json:"company"`
	Location    string       `json:"location"`
	Date        flexTime     `json:"date"`
	SalaryMin   flexFloat    `json:"salary_min"`
	SalaryMax   flexFloat    `json:"salary_max"`
	Tags        []flexString `json:"tags"`
	URL         string       `json:"url"`
	Description string       `json:"description"`
}

func remoteOK() *provider {
	return &provider{
		board: domain.Board{ID: "remoteok", Name: "Remote OK", Homepage: "https://remoteok.com"},
		ttl:   hour, version: 1, serverSide: false,
		fetch: func(ctx context.Context, p *provider, _ string) ([]domain.Job, error) {
			var body []remoteOKJob
			if err := getJSON(ctx, p.fetcher, "https://remoteok.com/api", defaultMaxBytes, &body); err != nil {
				return nil, err
			}
			// The first element is the legal notice, not a job.
			jobs := make([]remoteOKJob, 0, len(body))
			for _, j := range body {
				if j.ID != "" && j.Position != "" {
					jobs = append(jobs, j)
				}
			}
			return mapAll(p.board, jobs, func(j remoteOKJob) rawJob {
				location := j.Location
				if location == "" {
					location = "Worldwide"
				}
				return rawJob{ID: string(j.ID), Title: j.Position, Company: j.Company, Location: location,
					WorkplaceType: "Remote", PostedAt: j.Date.Time(),
					Salary: formatSalary(float64(j.SalaryMin), float64(j.SalaryMax), "", "annual"),
					Tags:   strs(j.Tags), URL: j.URL, Description: j.Description}
			}), nil
		},
	}
}

type himalayasJob struct {
	GUID         string       `json:"guid"`
	Title        string       `json:"title"`
	Company      string       `json:"companyName"`
	Restrictions []flexString `json:"locationRestrictions"`
	PubDate      flexTime     `json:"pubDate"`
	MinSalary    flexFloat    `json:"minSalary"`
	MaxSalary    flexFloat    `json:"maxSalary"`
	Currency     string       `json:"currency"`
	SalaryPeriod string       `json:"salaryPeriod"`
	Categories   []flexString `json:"categories"`
	Description  string       `json:"description"`
	Excerpt      string       `json:"excerpt"`
}

const himalayasPages = 5 // 20 results per page → up to 100

func himalayas() *provider {
	return &provider{
		board: domain.Board{ID: "himalayas", Name: "Himalayas", Homepage: "https://himalayas.app"},
		ttl:   hour, version: 1, serverSide: true,
		fetch: func(ctx context.Context, p *provider, keywords string) ([]domain.Job, error) {
			var all []domain.Job
			for page := 1; page <= himalayasPages; page++ {
				q := url.Values{"country": {"US"}, "page": {strconv.Itoa(page)}}
				if keywords != "" {
					q.Set("q", keywords)
				}
				var body struct {
					Jobs []himalayasJob `json:"jobs"`
				}
				if err := getJSON(ctx, p.fetcher, "https://himalayas.app/jobs/api/search?"+q.Encode(), defaultMaxBytes, &body); err != nil {
					return nil, err
				}
				batch := mapAll(p.board, body.Jobs, func(j himalayasJob) rawJob {
					location := strings.Join(strs(j.Restrictions), ", ")
					if location == "" {
						location = "Worldwide"
					}
					description := j.Description
					if description == "" {
						description = j.Excerpt
					}
					return rawJob{ID: j.GUID, Title: j.Title, Company: j.Company, Location: location,
						WorkplaceType: "Remote", PostedAt: j.PubDate.Time(),
						Salary: formatSalary(float64(j.MinSalary), float64(j.MaxSalary), j.Currency, j.SalaryPeriod),
						Tags:   strs(j.Categories), URL: j.GUID, Description: description}
				})
				all = append(all, batch...)
				if len(batch) < 20 {
					break
				}
			}
			return all, nil
		},
	}
}

type jobicyJob struct {
	ID              flexString `json:"id"`
	URL             string     `json:"url"`
	Title           string     `json:"jobTitle"`
	Company         string     `json:"companyName"`
	Geo             string     `json:"jobGeo"`
	PubDate         flexTime   `json:"pubDate"`
	SalaryMin       flexFloat  `json:"salaryMin"`
	SalaryMax       flexFloat  `json:"salaryMax"`
	AnnualSalaryMin flexFloat  `json:"annualSalaryMin"`
	AnnualSalaryMax flexFloat  `json:"annualSalaryMax"`
	SalaryCurrency  string     `json:"salaryCurrency"`
	SalaryPeriod    string     `json:"salaryPeriod"`
	Industry        flexList   `json:"jobIndustry"`
	Description     string     `json:"jobDescription"`
	Excerpt         string     `json:"jobExcerpt"`
}

func jobicy() *provider {
	return &provider{
		board: domain.Board{ID: "jobicy", Name: "Jobicy", Homepage: "https://jobicy.com"},
		ttl:   hour, version: 1, serverSide: true,
		fetch: func(ctx context.Context, p *provider, keywords string) ([]domain.Job, error) {
			q := url.Values{"geo": {"usa"}, "limit": {"100"}}
			if keywords != "" {
				q.Set("search", keywords)
			}
			var body struct {
				Jobs []jobicyJob `json:"jobs"`
			}
			if err := getJSON(ctx, p.fetcher, "https://jobicy.com/api/jobs?"+q.Encode(), defaultMaxBytes, &body); err != nil {
				return nil, err
			}
			return mapAll(p.board, body.Jobs, func(j jobicyJob) rawJob {
				lo, hi := float64(j.SalaryMin), float64(j.SalaryMax)
				if lo == 0 && hi == 0 {
					lo, hi = float64(j.AnnualSalaryMin), float64(j.AnnualSalaryMax)
				}
				period := j.SalaryPeriod
				if period == "" {
					period = "annual"
				}
				description := j.Description
				if description == "" {
					description = j.Excerpt
				}
				return rawJob{ID: string(j.ID), Title: j.Title, Company: j.Company, Location: j.Geo,
					WorkplaceType: "Remote", PostedAt: j.PubDate.Time(), Salary: formatSalary(lo, hi, j.SalaryCurrency, period),
					Tags: j.Industry, URL: j.URL, Description: description}
			}), nil
		},
	}
}

type workingNomadsJob struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Company     string   `json:"company_name"`
	Category    string   `json:"category_name"`
	Tags        flexList `json:"tags"`
	Location    string   `json:"location"`
	PubDate     flexTime `json:"pub_date"`
	Description string   `json:"description"`
}

func workingNomads() *provider {
	return &provider{
		board: domain.Board{ID: "workingnomads", Name: "Working Nomads", Homepage: "https://www.workingnomads.com"},
		ttl:   hour, version: 1, serverSide: false,
		fetch: func(ctx context.Context, p *provider, _ string) ([]domain.Job, error) {
			var body []workingNomadsJob
			if err := getJSON(ctx, p.fetcher, "https://www.workingnomads.com/api/exposed_jobs/", defaultMaxBytes, &body); err != nil {
				return nil, err
			}
			return mapAll(p.board, body, func(j workingNomadsJob) rawJob {
				tags := append([]string{j.Category}, j.Tags...)
				return rawJob{ID: j.URL, Title: j.Title, Company: j.Company, Location: j.Location, WorkplaceType: "Remote",
					PostedAt: j.PubDate.Time(), Tags: tags, URL: j.URL, Description: j.Description}
			}), nil
		},
	}
}
