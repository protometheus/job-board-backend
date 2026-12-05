package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/protometheus/claude-poc-backend/internal/domain"
)

type memResumes struct {
	r       StoredResume
	ok      bool
	loadErr error
}

func (m *memResumes) Load(context.Context) (StoredResume, bool, error) { return m.r, m.ok, m.loadErr }
func (m *memResumes) Save(_ context.Context, r StoredResume) error     { m.r, m.ok = r, true; return nil }
func (m *memResumes) Delete(context.Context) (bool, error) {
	was := m.ok
	m.r, m.ok = StoredResume{}, false
	return was, nil
}

// textExtractor treats the content as the text, capped like the real
// extractor's text limit, and rejects ".pdf".
type textExtractor struct{}

func (textExtractor) Extract(filename string, content []byte) (Extraction, error) {
	if filename == "cv.pdf" {
		return Extraction{}, ErrUnsupportedResume
	}
	return Extraction{Text: string(content[:min(len(content), 4096)]), Facts: domain.DocFacts{Format: "txt"}}, nil
}

func newResumeService(store ResumeStore) *ResumeService {
	return NewResumeService(ResumeDeps{Store: store, Extract: textExtractor{}, Now: func() time.Time { return now }})
}

func TestResumeUploadGetDelete(t *testing.T) {
	store := &memResumes{}
	svc := newResumeService(store)
	ctx := context.Background()

	r, view, err := svc.Upload(ctx, "cv.txt", []byte("Backend engineer. Backend APIs in Go, Python and PostgreSQL.\nsam@example.com"), "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Profile.ATS.Format != "txt" || len(r.Profile.ATS.Checks) == 0 || view.Contact["Email"] != "sam@example.com" ||
		!strings.Contains(view.Text, "Backend APIs") {
		t.Fatalf("ATS report %+v, view %+v", r.Profile.ATS, view)
	}
	if r.Filename != "cv.txt" || !r.UploadedAt.Equal(now) || r.InterpreterVersion != domain.InterpreterVersion ||
		!r.Profile.HasSkill("Go") || IsStale(r) {
		t.Fatalf("stored %+v", r)
	}
	if got, ok, _ := svc.Get(ctx); !ok || got.Filename != "cv.txt" {
		t.Fatalf("get = %+v, %v", got, ok)
	}
	if deleted, _ := svc.Delete(ctx); !deleted {
		t.Fatal("expected delete")
	}
	if _, ok, _ := svc.Get(ctx); ok {
		t.Fatal("resume should be gone")
	}
}

func TestResumeUploadRejects(t *testing.T) {
	svc := newResumeService(&memResumes{})
	ctx := context.Background()
	cases := []struct {
		name, file string
		content    []byte
		want       error
	}{
		{"empty", "cv.txt", nil, ErrUnreadableResume},
		{"10 MB is allowed", "cv.txt", []byte(strings.Repeat("Go ", MaxResumeBytes/3)), nil},
		{"too big", "cv.txt", make([]byte, MaxResumeBytes+1), ErrResumeTooLarge},
		{"unsupported", "cv.pdf", []byte("x"), ErrUnsupportedResume},
		{"no skills", "cv.txt", []byte("I like gardening."), ErrNoSkillsFound},
	}
	for _, c := range cases {
		if _, _, err := svc.Upload(ctx, c.file, c.content, ""); !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", c.name, err, c.want)
		}
	}
}

func TestIsStale(t *testing.T) {
	if !IsStale(StoredResume{InterpreterVersion: domain.InterpreterVersion - 1}) {
		t.Error("an older interpreter version is stale")
	}
}

func TestSearchScoresMatches(t *testing.T) {
	filler := strings.Repeat(" Build and run services.", 4) // descriptions need domain.MinDescriptionChars
	src := &fakeSource{id: "a", jobs: []domain.Job{
		mkJob("a", 1, func(j *domain.Job) { j.Title = "Go Engineer"; j.Description = "Go, Kubernetes and AWS." + filler }),
		mkJob("a", 2, func(j *domain.Job) { j.Title = "Software Engineer"; j.Description = "Generalist role." + filler }),
	}}
	profile := domain.ResumeProfile{Skills: []domain.SkillHit{{Name: "Go"}, {Name: "Kubernetes"}, {Name: "AWS"}}}
	cases := []struct {
		name    string
		resumes ResumeReader
		scored  bool
	}{
		{"no store", nil, false},
		{"no resume", &memResumes{}, false},
		{"store error", &memResumes{loadErr: errors.New("disk")}, false},
		{"resume", &memResumes{r: StoredResume{Profile: profile}, ok: true}, true},
	}
	for _, c := range cases {
		s := NewBoardSearch(BoardSearchDeps{Sources: []JobSource{src}, Cache: newMemCache(), Resumes: c.resumes,
			Now: func() time.Time { return now }, PageSize: 25})
		page, err := s.Search(context.Background(), SearchParams{Sources: []string{"a"}})
		if err != nil || len(page.Jobs) != 2 {
			t.Fatalf("%s: %v, %d jobs", c.name, err, len(page.Jobs))
		}
		for _, j := range page.Jobs {
			wantScore := c.scored && j.Title == "Go Engineer" // the generalist job names too few skills
			if (j.Match != nil) != wantScore {
				t.Errorf("%s: %s match = %+v", c.name, j.Title, j.Match)
			}
			if wantScore && j.Match.Score != 100 {
				t.Errorf("%s: score %d, want 100", c.name, j.Match.Score)
			}
		}
	}
}

func TestResumeUploadWithTargetRole(t *testing.T) {
	store := &memResumes{}
	svc := newResumeService(store)
	r, _, err := svc.Upload(context.Background(), "cv.txt", []byte("Backend engineer: Go, Python and PostgreSQL."), "Senior Go Engineer")
	if err != nil {
		t.Fatal(err)
	}
	if r.Profile.Target == nil || !r.Profile.Target.Recognized || r.Profile.Target.Title != "Senior Go Engineer" {
		t.Fatalf("target = %+v", r.Profile.Target)
	}
	saved, ok, _ := store.Load(context.Background())
	if !ok || saved.Profile.Target == nil {
		t.Fatal("the target report must be saved with the interpretation")
	}
}

func TestResumeRetarget(t *testing.T) {
	store := &memResumes{}
	svc := newResumeService(store)
	ctx := context.Background()
	if _, ok, err := svc.Retarget(ctx, "Go Engineer"); ok || err != nil {
		t.Fatalf("no resume: ok %v, err %v", ok, err)
	}
	text := []byte("Backend engineer. Built backend APIs in Go, Python and PostgreSQL.")
	if _, _, err := svc.Upload(ctx, "cv.txt", text, "Frontend Engineer"); err != nil {
		t.Fatal(err)
	}
	r, ok, err := svc.Retarget(ctx, "Senior Backend Engineer")
	if err != nil || !ok || r.Profile.Target == nil || r.Profile.Target.Title != "Senior Backend Engineer" {
		t.Fatalf("retarget = %+v, %v, %v", r.Profile.Target, ok, err)
	}
	// The same fit as uploading with that title: the saved profile holds all it needs.
	fresh, _, _ := newResumeService(&memResumes{}).Upload(ctx, "cv.txt", text, "Senior Backend Engineer")
	if r.Profile.Target.Score != fresh.Profile.Target.Score {
		t.Errorf("retarget score %d, upload score %d", r.Profile.Target.Score, fresh.Profile.Target.Score)
	}
	if saved, _, _ := store.Load(ctx); saved.Profile.Target.Title != "Senior Backend Engineer" || saved.Filename != "cv.txt" {
		t.Errorf("saved %+v", saved)
	}
	if r, _, _ := svc.Retarget(ctx, ""); r.Profile.Target != nil {
		t.Error("an empty title clears the target")
	}
}

func TestSearchSortsByMatch(t *testing.T) {
	filler := strings.Repeat(" Build and run services.", 4)
	src := &fakeSource{id: "a", jobs: []domain.Job{
		mkJob("a", 1, func(j *domain.Job) { j.Title = "Software Engineer"; j.Description = "Generalist role." + filler }),
		mkJob("a", 2, func(j *domain.Job) { j.Title = "Java Engineer"; j.Description = "Java, Spring and Kafka." + filler }),
		mkJob("a", 3, func(j *domain.Job) { j.Title = "Go Engineer"; j.Description = "Go, Kubernetes and AWS." + filler }),
	}}
	profile := domain.ResumeProfile{Skills: []domain.SkillHit{{Name: "Go"}, {Name: "Kubernetes"}, {Name: "AWS"}}}
	s := NewBoardSearch(BoardSearchDeps{Sources: []JobSource{src}, Cache: newMemCache(),
		Resumes: &memResumes{r: StoredResume{Profile: profile}, ok: true}, Now: func() time.Time { return now }, PageSize: 25})
	page, err := s.Search(context.Background(), SearchParams{Sources: []string{"a"}, Sort: "match"})
	if err != nil || page.Sort != "match" || len(page.Jobs) != 3 {
		t.Fatalf("%v, sort %q, %d jobs", err, page.Sort, len(page.Jobs))
	}
	var titles []string
	for _, j := range page.Jobs {
		titles = append(titles, j.Title)
	}
	if want := "Go Engineer,Java Engineer,Software Engineer"; strings.Join(titles, ",") != want {
		t.Errorf("order %v, want %s (unscored last)", titles, want)
	}
}

func TestResumeEditSkills(t *testing.T) {
	store := &memResumes{}
	svc := newResumeService(store)
	ctx := context.Background()
	if _, ok, err := svc.EditSkills(ctx, []string{"Go"}, nil); ok || err != nil {
		t.Fatalf("no resume: ok %v, err %v", ok, err)
	}
	if _, _, err := svc.Upload(ctx, "cv.txt", []byte("Backend engineer. Backend APIs in Go and Java."), "Backend Engineer"); err != nil {
		t.Fatal(err)
	}
	before, _, _ := store.Load(ctx)
	r, ok, err := svc.EditSkills(ctx, []string{"PostgreSQL", "Docker"}, []string{"Java"})
	if err != nil || !ok || !r.Profile.HasSkill("PostgreSQL") || r.Profile.HasSkill("Java") {
		t.Fatalf("edit = %+v, %v, %v", r.Profile.Skills, ok, err)
	}
	for _, c := range r.Profile.ATS.Checks {
		if c.ID == "keywords" && !strings.Contains(c.Detail, fmt.Sprintf("%d recognized", len(r.Profile.Skills))) {
			t.Errorf("the ATS keywords check should count the edited skills: %+v", c)
		}
	}
	if r.Profile.ATS.Score < before.Profile.ATS.Score {
		t.Errorf("adding skills can't lower the ATS score: %d → %d", before.Profile.ATS.Score, r.Profile.ATS.Score)
	}
	if r.Profile.Target == nil || r.Profile.Target.Score <= before.Profile.Target.Score {
		t.Errorf("the target fit should be rescored upward: %d → %+v", before.Profile.Target.Score, r.Profile.Target)
	}
	if _, _, err := svc.EditSkills(ctx, []string{"Juggling"}, nil); !errors.Is(err, ErrUnknownSkill) {
		t.Errorf("unknown skill: %v", err)
	}
	all := []string{}
	for _, s := range r.Profile.Skills {
		all = append(all, s.Name)
	}
	if _, _, err := svc.EditSkills(ctx, nil, all); !errors.Is(err, ErrNoSkillsLeft) {
		t.Errorf("removing every skill: %v", err)
	}
	if saved, _, _ := store.Load(ctx); saved.Profile.HasSkill("Juggling") || !saved.Profile.HasSkill("Docker") {
		t.Error("a rejected edit must change nothing")
	}
}

func TestSearchFilters(t *testing.T) {
	filler := strings.Repeat(" Build and run services.", 4)
	src := &fakeSource{id: "a", jobs: []domain.Job{
		mkJob("a", 1, func(j *domain.Job) {
			j.Title = "Senior Go Engineer"
			j.Company = "Acme"
			j.Salary = "$150k"
			j.Description = "Go." + filler
		}),
		mkJob("a", 2, func(j *domain.Job) {
			j.Title = "Software Engineer"
			j.Company = "Globex"
			j.WorkplaceType = "Hybrid"
			j.Description = "Java." + filler
		}),
	}}
	s := NewBoardSearch(BoardSearchDeps{Sources: []JobSource{src}, Cache: newMemCache(), Now: func() time.Time { return now }, PageSize: 25})
	count := func(p SearchParams) int {
		p.Sources = []string{"a"}
		page, err := s.Search(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return page.Total
	}
	for name, c := range map[string]struct {
		p    SearchParams
		want int
	}{
		"none":         {SearchParams{}, 2},
		"remote":       {SearchParams{FullyRemote: true}, 1},
		"salary":       {SearchParams{SalaryListed: true}, 1},
		"level":        {SearchParams{Levels: []string{"mid", "bogus"}}, 1},
		"exclude":      {SearchParams{ExcludeCompanies: []string{"acme", "globex"}}, 0},
		"senior+staff": {SearchParams{Levels: []string{"senior", "staff"}}, 1},
	} {
		if got := count(c.p); got != c.want {
			t.Errorf("%s: %d jobs, want %d", name, got, c.want)
		}
	}
}
