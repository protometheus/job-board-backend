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
// Terms honored: Remote OK and Jobicy require crediting the board and linking
// to the original posting; Remote OK's logo is trademarked (never used).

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
	ApplyURL    string       `json:"apply_url"`
	Description string       `json:"description"`
}

func remoteOK() *provider {
	return &provider{
		board: domain.Board{ID: "remoteok", Name: "Remote OK", Homepage: "https://remoteok.com"},
		ttl:   hour, version: 4, serverSide: false,
		fetch: single(func(ctx context.Context, p *provider, _ string) ([]domain.Job, error) {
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
					Tags:   strs(j.Tags), URL: j.URL, ApplyURL: j.ApplyURL, Description: j.Description}
			}), nil
		}),
	}
}

type himalayasJob struct {
	GUID         string       `json:"guid"`
	Title        string       `json:"title"`
	ApplyURL     string       `json:"applicationLink"`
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

// himalayasPageSize is how many jobs one Himalayas page holds; a shorter page is the last.
const himalayasPageSize = 20

// himalayas is read one page (20 US jobs) per batch, only as far as searches need.
func himalayas() *provider {
	return &provider{
		board: domain.Board{ID: "himalayas", Name: "Himalayas", Homepage: "https://himalayas.app"},
		ttl:   hour, version: 5, serverSide: true,
		fetch: paged(1, func(ctx context.Context, p *provider, keywords string, page int) ([]domain.Job, bool, error) {
			q := url.Values{"country": {"US"}, "page": {strconv.Itoa(page)}}
			if keywords != "" {
				q.Set("q", keywords)
			}
			var body struct {
				Jobs []himalayasJob `json:"jobs"`
			}
			if err := getJSON(ctx, p.fetcher, "https://himalayas.app/jobs/api/search?"+q.Encode(), defaultMaxBytes, &body); err != nil {
				return nil, false, err
			}
			jobs := mapAll(p.board, body.Jobs, func(j himalayasJob) rawJob {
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
					Tags:   strs(j.Categories), URL: j.GUID, ApplyURL: j.ApplyURL, Description: description}
			})
			return jobs, len(body.Jobs) == himalayasPageSize, nil
		}),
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

// jobicyIndustries are the tech industries read, one per batch, largest first.
// Jobicy returns at most 100 jobs per request, so one request per industry
// reaches far more US jobs than one unfiltered request.
var jobicyIndustries = []string{"dev", "engineering", "data-science", "devops"}

func jobicy() *provider {
	return &provider{
		board: domain.Board{ID: "jobicy", Name: "Jobicy", Homepage: "https://jobicy.com"},
		ttl:   hour, version: 5, serverSide: true,
		fetch: indexed(len(jobicyIndustries), func(ctx context.Context, p *provider, keywords string, i int) ([]domain.Job, error) {
			q := url.Values{"geo": {"usa"}, "industry": {jobicyIndustries[i]}, "count": {"100"}}
			if keywords != "" {
				q.Set("tag", keywords)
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
		}),
	}
}
