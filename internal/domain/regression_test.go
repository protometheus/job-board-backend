package domain

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/protometheus/job-board-backend/internal/golden"
)

// The policy corpus (testdata/regression_jobs.json) pins the US-only, remote,
// tech, relevance, location and repost policies with made-up postings, and
// records how made-up resumes are read (testdata/golden/resume_corpus.json).
type corpus struct {
	Jobs      []corpusJob `json:"jobs"`
	Relevance []struct {
		Query string   `json:"query"`
		Order []string `json:"order"`
	} `json:"relevance"`
	Locations []struct {
		Job      string `json:"job"`
		Location string `json:"location"`
		Matches  bool   `json:"matches"`
	} `json:"locations"`
	Reposts struct {
		Keys []struct {
			Title, Company string
			SameAs         struct{ Title, Company string } `json:"sameAs"`
			Same           bool                            `json:"same"`
		} `json:"keys"`
		Postings []struct {
			Name          string   `json:"name"`
			Times         []string `json:"times"`
			SeparatePosts int      `json:"separatePosts"`
			Last          string   `json:"last"`
		} `json:"postings"`
	} `json:"reposts"`
	Resumes []struct {
		Name   string `json:"name"`
		Target string `json:"target"`
		Text   string `json:"text"`
	} `json:"resumes"`
}

type corpusJob struct {
	Name           string   `json:"name"`
	Title          string   `json:"title"`
	Company        string   `json:"company"`
	Location       string   `json:"location"`
	WorkplaceType  string   `json:"workplaceType"`
	Tags           []string `json:"tags"`
	Description    string   `json:"description"`
	USOnly         bool     `json:"usOnly"`
	Remote         bool     `json:"remote"`
	Tech           bool     `json:"tech"`
	HasDescription bool     `json:"hasDescription"`
}

func (c corpusJob) job() Job {
	return Job{ID: c.Name, Title: c.Title, Company: c.Company, Location: c.Location, WorkplaceType: c.WorkplaceType, Tags: c.Tags,
		Description: c.Description,
		SearchText:  strings.ToLower(c.Title + " " + c.Company + " " + c.Location + " " + strings.Join(c.Tags, " ") + " " + c.Description)}
}

func loadCorpus(t *testing.T) (corpus, map[string]Job) {
	t.Helper()
	raw, err := os.ReadFile("testdata/regression_jobs.json")
	if err != nil {
		t.Fatal(err)
	}
	var c corpus
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	byName := map[string]Job{}
	for _, cj := range c.Jobs {
		byName[cj.Name] = cj.job()
	}
	return c, byName
}

func TestCorpusJobPolicies(t *testing.T) {
	c, _ := loadCorpus(t)
	for _, cj := range c.Jobs {
		j := cj.job()
		if got := IsUSLocation(j.Location); got != cj.USOnly {
			t.Errorf("%s: IsUSLocation(%q) = %v, want %v", cj.Name, j.Location, got, cj.USOnly)
		}
		if got := IsRemoteFriendly(j); got != cj.Remote {
			t.Errorf("%s: IsRemoteFriendly = %v, want %v", cj.Name, got, cj.Remote)
		}
		if got := IsTechJob(j); got != cj.Tech {
			t.Errorf("%s: IsTechJob(%q) = %v, want %v", cj.Name, j.Title, got, cj.Tech)
		}
		if got := HasDescription(j); got != cj.HasDescription {
			t.Errorf("%s: HasDescription = %v, want %v", cj.Name, got, cj.HasDescription)
		}
	}
}

func TestCorpusRelevanceOrder(t *testing.T) {
	c, _ := loadCorpus(t)
	for _, r := range c.Relevance {
		q := BuildQuery(r.Query)
		type scored struct {
			name  string
			score int
		}
		var hits []scored
		for _, cj := range c.Jobs {
			if s := Relevance(cj.job(), q); s > 0 {
				hits = append(hits, scored{cj.Name, s})
			}
		}
		sort.SliceStable(hits, func(i, k int) bool { return hits[i].score > hits[k].score })
		got := []string{}
		for _, h := range hits {
			got = append(got, h.name)
		}
		if strings.Join(got, ",") != strings.Join(r.Order, ",") {
			t.Errorf("query %q: order = %v, want %v", r.Query, got, r.Order)
		}
	}
}

func TestCorpusLocations(t *testing.T) {
	c, jobs := loadCorpus(t)
	for _, l := range c.Locations {
		if got := MatchesLocation(jobs[l.Job], l.Location); got != l.Matches {
			t.Errorf("MatchesLocation(%s, %q) = %v, want %v", l.Job, l.Location, got, l.Matches)
		}
	}
}

func TestCorpusReposts(t *testing.T) {
	c, _ := loadCorpus(t)
	for _, k := range c.Reposts.Keys {
		a, b := Job{Title: k.Title, Company: k.Company}, Job{Title: k.SameAs.Title, Company: k.SameAs.Company}
		if same := RepostKey(a) != "" && RepostKey(a) == RepostKey(b); same != k.Same {
			t.Errorf("%+v: same job = %v, want %v", k, same, k.Same)
		}
	}
	for _, p := range c.Reposts.Postings {
		var times []time.Time
		for _, s := range p.Times {
			ts, err := time.Parse(time.RFC3339, s)
			if err != nil {
				t.Fatal(err)
			}
			times = append(times, ts)
		}
		count, last := SummarizePosts(times)
		lastText := ""
		if !last.IsZero() {
			lastText = last.UTC().Format(time.RFC3339)
		}
		if count+boolInt(len(times) > 0) != p.SeparatePosts || lastText != p.Last {
			t.Errorf("%s: %d reposts, last %q; want %d separate posts, last %q", p.Name, count, lastText, p.SeparatePosts, p.Last)
		}
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestCorpusResumes records, for each made-up resume, how it is interpreted,
// its ATS report, its review and its match against every tech job above.
func TestCorpusResumes(t *testing.T) {
	c, _ := loadCorpus(t)
	type matchRow struct {
		Job   string
		Match *Match
	}
	type row struct {
		Name        string
		Profile     ResumeProfile
		ATSView     ATSView
		Target      *TargetReport `json:",omitempty"`
		Suggestions []Suggestion
		ReviewScore int
		Matches     []matchRow
	}
	var rows []row
	for _, r := range c.Resumes {
		p := InterpretResume(r.Text)
		report, view := AnalyzeATS(r.Text, DocFacts{Format: "txt"}, len(p.Skills))
		p.ATS = report
		out := row{Name: r.Name, Profile: p, ATSView: view, Suggestions: ReviewResume(r.Text, r.Target)}
		out.ReviewScore = ReviewScore(r.Text, out.Suggestions)
		if r.Target != "" {
			tr := AnalyzeTarget(r.Target, p)
			out.Target = &tr
		}
		for _, cj := range c.Jobs {
			if m, ok := MatchJob(cj.job(), p); ok && cj.Tech {
				out.Matches = append(out.Matches, matchRow{cj.Name, &m})
			}
		}
		rows = append(rows, out)
	}
	golden.JSON(t, "resume_corpus", rows)
}
