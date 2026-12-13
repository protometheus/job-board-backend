package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/protometheus/job-board-backend/internal/adapter/resumetext"
	"github.com/protometheus/job-board-backend/internal/adapter/storage/sqlite"
	"github.com/protometheus/job-board-backend/internal/domain"
	"github.com/protometheus/job-board-backend/internal/usecase"
)

// goldenNow is the fixed clock of the golden tests, so every timestamp in a response is deterministic.
var goldenNow = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

// fixtureSource is a job board serving fixed jobs (or a fixed failure).
type fixtureSource struct {
	board domain.Board
	jobs  []domain.Job
	err   error
}

func (f fixtureSource) Board() domain.Board    { return f.board }
func (fixtureSource) TTL() time.Duration       { return time.Hour }
func (fixtureSource) CacheVersion() int        { return 1 }
func (fixtureSource) SearchesServerSide() bool { return false }
func (f fixtureSource) FetchBatch(context.Context, string, string) (usecase.Batch, error) {
	return usecase.Batch{Jobs: f.jobs}, f.err
}

const longText = " The team builds and runs services used by thousands of customers every day, and values clear writing and steady delivery."

func fixtureJob(source, id, title, company, location, workplace string, daysAgo int, salary, requirements string, tags ...string) domain.Job {
	desc := "About the role." + longText + "\n\nRequirements\n" + requirements
	return domain.Job{ID: source + ":" + id, Source: source, SourceName: strings.ToUpper(source[:1]) + source[1:], Title: title,
		Company: company, Location: location, WorkplaceType: workplace, PostedAt: goldenNow.Add(-time.Duration(daysAgo) * 24 * time.Hour),
		Salary: salary, Tags: tags, URL: "https://example.com/" + source + "/" + id, ApplyURL: "https://example.com/" + source + "/" + id + "/apply",
		Description: desc, SearchText: strings.ToLower(title + " " + company + " " + desc + " " + strings.Join(tags, " "))}
}

func fixtureSources() []usecase.JobSource {
	remotive := []domain.Job{
		fixtureJob("remotive", "1", "Senior Go Engineer", "Acme", "USA Only", "Remote", 2, "$150K – $190K/yr", "- Go, PostgreSQL and AWS experience", "Go", "Postgres"),
		fixtureJob("remotive", "2", "Frontend Developer", "Globex", "United States", "Hybrid", 5, "", "- React, TypeScript and CSS", "React", "TypeScript"),
		fixtureJob("remotive", "3", "Backend Engineer", "Berlin GmbH", "Germany", "Remote", 1, "", "- Java and Kafka", "Java"),
		fixtureJob("remotive", "4", "Sales Manager", "Hooli", "USA", "Remote", 1, "", "- Close deals with enterprise buyers"),
		fixtureJob("remotive", "5", "Platform Engineer", "Umbrella", "USA", "On-site", 3, "", "- Kubernetes and Terraform", "DevOps"),
		{ID: "remotive:6", Source: "remotive", Title: "Go Developer", Company: "Tiny", Location: "USA", WorkplaceType: "Remote", Description: "Short."},
	}
	jobicy := []domain.Job{
		fixtureJob("jobicy", "1", "Data Scientist", "Initech", "USA", "Remote", 8, "", "- Python, SQL and machine learning", "Python", "SQL"),
		fixtureJob("jobicy", "2", "Senior Go Engineer", "Acme", "USA Only", "Remote", 9, "$150K – $190K/yr", "- Go, PostgreSQL and AWS experience", "Go"),
		fixtureJob("jobicy", "3", "Junior QA Engineer", "Soylent", "Remote - California", "Remote", 40, "", "- Test automation with Python", "QA"),
	}
	return []usecase.JobSource{
		fixtureSource{board: domain.Board{ID: "remotive", Name: "Remotive", Homepage: "https://remotive.com"}, jobs: remotive},
		fixtureSource{board: domain.Board{ID: "jobicy", Name: "Jobicy", Homepage: "https://jobicy.com"}, jobs: jobicy},
		fixtureSource{board: domain.Board{ID: "flaky", Name: "Flaky", Homepage: "https://flaky.example"}, err: errors.New("HTTP 503")},
	}
}

// goldenServer wires the real use cases and an in-memory SQLite database to the
// handler; only the job boards are fixtures. Resume review uses the rules.
func goldenServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := sqlite.Open(":memory:", func() time.Time { return goldenNow })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	search := usecase.NewBoardSearch(usecase.BoardSearchDeps{Sources: fixtureSources(), Cache: db.Cache(), History: db.History(),
		Resumes: db.Resumes(), Now: func() time.Time { return goldenNow }, PageSize: 2})
	return NewHandler(Deps{
		Search:       search,
		Status:       usecase.NewStatusService(usecase.StatusDeps{Search: search, Storage: db, Now: func() time.Time { return goldenNow }, StartedAt: goldenNow.Add(-time.Hour), Version: "test"}),
		Resumes:      usecase.NewResumeService(usecase.ResumeDeps{Store: db.Resumes(), Extract: resumetext.Extractor{}, Now: func() time.Time { return goldenNow }}),
		Reviews:      usecase.NewReviewService(usecase.RuleReviewer{}),
		AllowedHosts: []string{host}, AllowedOrigins: []string{appOrigin},
	})
}
