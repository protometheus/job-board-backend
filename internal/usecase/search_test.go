package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/protometheus/job-board-backend/internal/domain"
)

var now = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func daysAgo(d float64) time.Time { return now.Add(-time.Duration(d * float64(24*time.Hour))) }

// memCache is an in-memory Cache for tests.
type memCache struct {
	mu   sync.Mutex
	data map[string][]byte
	at   map[string]time.Time
}

func newMemCache() *memCache { return &memCache{data: map[string][]byte{}, at: map[string]time.Time{}} }

func (c *memCache) Get(_ context.Context, key string, dst any) (time.Time, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.data[key]
	if !ok {
		return time.Time{}, false, nil
	}
	return c.at[key], true, json.Unmarshal(b, dst)
}

func (c *memCache) Set(_ context.Context, key string, v any, _ time.Duration) error {
	b, err := json.Marshal(v)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[key], c.at[key] = b, now
	return err
}

func (c *memCache) Clear(context.Context) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(c.data)
	c.data, c.at = map[string][]byte{}, map[string]time.Time{}
	return n, nil
}

func (c *memCache) PurgeExpired(context.Context) (int, error) { return 0, nil }

// memHistory is an in-memory PostingHistory for tests.
type memHistory struct {
	mu    sync.Mutex
	times map[string]map[string]time.Time
}

func newMemHistory() *memHistory { return &memHistory{times: map[string]map[string]time.Time{}} }

func (h *memHistory) Record(_ context.Context, ps []Posting) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range ps {
		if h.times[p.Key] == nil {
			h.times[p.Key] = map[string]time.Time{}
		}
		if _, seen := h.times[p.Key][p.URL]; !seen {
			h.times[p.Key][p.URL] = p.PostedAt
		}
	}
	return nil
}

func (h *memHistory) PostedTimes(_ context.Context, key string) ([]time.Time, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []time.Time
	for _, t := range h.times[key] {
		out = append(out, t)
	}
	return out, nil
}

func (h *memHistory) PurgeOlderThan(context.Context, time.Time) (int, error) { return 0, nil }

// fakeSource is a JobSource returning fixed jobs (or an error), batchSize at
// a time (0 = all in one batch). The cursor is the next batch's index.
type fakeSource struct {
	id         string
	jobs       []domain.Job
	batchSize  int
	err        error
	serverSide bool
	calls      atomic.Int32
	delay      time.Duration
}

func (f *fakeSource) Board() domain.Board {
	return domain.Board{ID: f.id, Name: f.id, Homepage: "https://" + f.id + ".example"}
}
func (f *fakeSource) TTL() time.Duration       { return time.Minute }
func (f *fakeSource) CacheVersion() int        { return 1 }
func (f *fakeSource) SearchesServerSide() bool { return f.serverSide }
func (f *fakeSource) FetchBatch(_ context.Context, _, cursor string) (Batch, error) {
	f.calls.Add(1)
	time.Sleep(f.delay)
	if f.err != nil {
		return Batch{}, f.err
	}
	size := f.batchSize
	if size == 0 {
		size = max(1, len(f.jobs))
	}
	start := 0
	if cursor != "" {
		start, _ = strconv.Atoi(cursor)
	}
	end := min(start+size, len(f.jobs))
	b := Batch{Jobs: f.jobs[start:end]}
	if end < len(f.jobs) {
		b.Next = strconv.Itoa(end)
	}
	return b, nil
}

func mkJob(source string, i int, edit func(*domain.Job)) domain.Job {
	j := domain.Job{ID: fmt.Sprintf("%s:%d", source, i), Source: source, SourceName: source,
		Title: fmt.Sprintf("%s engineer %d", source, i), Company: fmt.Sprintf("Co %d", i), Location: "USA Only",
		WorkplaceType: "Remote", PostedAt: daysAgo(float64(i%28) + 1), URL: fmt.Sprintf("https://%s.example/%d", source, i),
		Description: strings.Repeat("Build and run services. ", 5), SearchText: fmt.Sprintf("%s engineer %d", source, i)}
	if edit != nil {
		edit(&j)
	}
	return j
}

func many(source string, n int) []domain.Job {
	out := make([]domain.Job, n)
	for i := range out {
		out[i] = mkJob(source, i, nil)
	}
	return out
}

func newSearch(history PostingHistory, sources ...JobSource) *BoardSearch {
	return NewBoardSearch(BoardSearchDeps{Sources: sources, Cache: newMemCache(), History: history,
		Now: func() time.Time { return now }, PageSize: 25})
}

func ids(jobs []domain.RankedJob) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = j.ID
	}
	return out
}

func TestInterleave(t *testing.T) {
	a := []domain.Job{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	got := interleave([][]domain.Job{a, {{ID: "a"}}, {{ID: "x"}, {ID: "y"}}})
	want := "1,a,x,2,y,3"
	if s := joinIDs(got); s != want {
		t.Errorf("interleave = %s, want %s", s, want)
	}
}

func joinIDs(jobs []domain.Job) string {
	s := ""
	for i, j := range jobs {
		if i > 0 {
			s += ","
		}
		s += j.ID
	}
	return s
}

func search(t *testing.T, s *BoardSearch, page int) SearchPage {
	t.Helper()
	p, err := s.Search(context.Background(), SearchParams{Keywords: "engineer", Sources: []string{"a", "b"}, MaxAge: "any", Page: page})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBatchesLoadOnlyWhenPagesNeedThem(t *testing.T) {
	a := &fakeSource{id: "a", jobs: many("a", 200), batchSize: 50}
	b := &fakeSource{id: "b", jobs: many("b", 200), batchSize: 50}
	s := newSearch(nil, a, b)

	p1 := search(t, s, 1)
	if p1.Total != 100 || !p1.HasMore || len(p1.Jobs) != 25 || p1.Jobs[0].Source != "a" || p1.Jobs[1].Source != "b" {
		t.Fatalf("page 1 = total %d hasMore %v len %d", p1.Total, p1.HasMore, len(p1.Jobs))
	}
	if p4 := search(t, s, 4); !p4.Cached || p4.Total != 100 || a.calls.Load() != 1 || b.calls.Load() != 1 {
		t.Errorf("pages within the first batches reuse them: cached %v total %d calls %d/%d", p4.Cached, p4.Total, a.calls.Load(), b.calls.Load())
	}
	if p5 := search(t, s, 5); p5.Cached || p5.Total != 200 || !p5.HasMore || a.calls.Load() != 2 || b.calls.Load() != 2 {
		t.Errorf("page 5 fetches exactly one more batch per board: total %d calls %d/%d", p5.Total, a.calls.Load(), b.calls.Load())
	}
	if again := search(t, s, 1); strings.Join(ids(again.Jobs), ",") != strings.Join(ids(p1.Jobs), ",") {
		t.Error("loading more must not move jobs already shown")
	}
	end := search(t, s, 99)
	if end.Total != 400 || end.HasMore || end.Page != 16 || a.calls.Load() != 4 {
		t.Errorf("all batches = total %d hasMore %v page %d calls %d", end.Total, end.HasMore, end.Page, a.calls.Load())
	}
}

func TestOneRequestFetchesABoundedNumberOfBatches(t *testing.T) {
	a := &fakeSource{id: "a", jobs: many("a", 1000), batchSize: 1}
	s := newSearch(nil, a)
	p, _ := s.Search(context.Background(), SearchParams{Sources: []string{"a"}, MaxAge: "any"})
	if a.calls.Load() != maxRoundsPerRequest || p.Total != maxRoundsPerRequest || !p.HasMore {
		t.Errorf("calls %d total %d hasMore %v, want %d batches then stop", a.calls.Load(), p.Total, p.HasMore, maxRoundsPerRequest)
	}
}

func TestConcurrentLoadMoreAppendsEachBatchOnce(t *testing.T) {
	a := &fakeSource{id: "a", jobs: many("a", 100), batchSize: 25, delay: 5 * time.Millisecond}
	b := &fakeSource{id: "b", jobs: many("b", 100), batchSize: 25, delay: 5 * time.Millisecond}
	s := newSearch(nil, a, b)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); search(t, s, 3) }()
	}
	wg.Wait()
	all := search(t, s, 99)
	if all.Total != 200 || a.calls.Load() != 4 || b.calls.Load() != 4 {
		t.Errorf("total %d calls %d/%d, want 200 and each batch fetched once", all.Total, a.calls.Load(), b.calls.Load())
	}
}

func TestPolicyFiltering(t *testing.T) {
	src := &fakeSource{id: "a", jobs: []domain.Job{
		mkJob("a", 1, func(j *domain.Job) { j.Location = "Worldwide" }),
		mkJob("a", 2, func(j *domain.Job) { j.Location = "Latin America" }),
		mkJob("a", 3, func(j *domain.Job) { j.Location = "UK Only" }),
		mkJob("a", 4, func(j *domain.Job) { j.Location = "Canada, United States" }),
		mkJob("a", 5, func(j *domain.Job) { j.WorkplaceType = "On-site" }),
		mkJob("a", 6, func(j *domain.Job) { j.Title = "Engineer (On-site, Austin)" }),
		mkJob("a", 7, func(j *domain.Job) { j.WorkplaceType = "Hybrid" }),
		mkJob("a", 8, func(j *domain.Job) { j.Title = "Mechanical Engineer" }),
		mkJob("a", 9, func(j *domain.Job) { j.Title = "Account Executive" }),
		mkJob("a", 10, func(j *domain.Job) { j.Description = "See website" }),
		mkJob("a", 11, func(j *domain.Job) {
			j.Location, j.Description = "Anywhere in the World", strings.Repeat("You must reside in the United States. ", 3)
		}),
	}}
	page, _ := newSearch(nil, src).Search(context.Background(), SearchParams{Sources: []string{"a"}, MaxAge: "any"})
	got := map[string]bool{}
	for _, id := range ids(page.Jobs) {
		got[id] = true
	}
	if len(got) != 3 || !got["a:4"] || !got["a:7"] || !got["a:11"] {
		t.Errorf("kept %v, want only a:4, a:7 and a:11 (US + remote-friendly + tech + description)", ids(page.Jobs))
	}
}

func TestAgeFilterNearMaxAndSort(t *testing.T) {
	src := &fakeSource{id: "a", jobs: []domain.Job{
		mkJob("a", 1, func(j *domain.Job) { j.PostedAt = daysAgo(2) }),
		mkJob("a", 2, func(j *domain.Job) { j.PostedAt = daysAgo(25) }),
		mkJob("a", 3, func(j *domain.Job) { j.PostedAt = daysAgo(31) }),
		mkJob("a", 4, func(j *domain.Job) { j.PostedAt = time.Time{} }),
	}}
	s := newSearch(nil, src)
	ctx := context.Background()

	def, _ := s.Search(ctx, SearchParams{Sources: []string{"a"}})
	if def.MaxAge != "30" || def.Total != 2 || def.NearMaxCount != 1 {
		t.Errorf("default = maxAge %s total %d near %d", def.MaxAge, def.Total, def.NearMaxCount)
	}
	any, _ := s.Search(ctx, SearchParams{Sources: []string{"a"}, MaxAge: "any"})
	if any.Total != 4 || any.NearMaxCount != 0 || !any.Cached {
		t.Errorf("any = total %d near %d cached %v", any.Total, any.NearMaxCount, any.Cached)
	}
	newest, _ := s.Search(ctx, SearchParams{Sources: []string{"a"}, MaxAge: "any", Sort: "newest"})
	if got := ids(newest.Jobs); got[0] != "a:1" || got[len(got)-1] != "a:4" {
		t.Errorf("newest order = %v (undated last)", got)
	}
}

func TestAgeFilterReflectedInBoardCounts(t *testing.T) {
	old := make([]domain.Job, 30)
	fresh := make([]domain.Job, 30)
	for i := range old {
		old[i] = mkJob("old", i, func(j *domain.Job) { j.PostedAt = daysAgo(60) })
		fresh[i] = mkJob("new", i, func(j *domain.Job) { j.PostedAt = daysAgo(3) })
	}
	page, _ := newSearch(nil, &fakeSource{id: "old", jobs: old}, &fakeSource{id: "new", jobs: fresh}).
		Search(context.Background(), SearchParams{Sources: []string{"old", "new"}, MaxAge: "30"})
	if page.Total != 30 {
		t.Fatalf("total = %d", page.Total)
	}
	for _, st := range page.Sources {
		if st.Board.ID == "old" && st.Count != 0 {
			t.Error("per-board counts should reflect the age filter")
		}
	}
}

func TestFailingBoardAndNoValidSources(t *testing.T) {
	ok := &fakeSource{id: "ok", jobs: []domain.Job{mkJob("ok", 1, nil)}}
	bad := &fakeSource{id: "bad", err: errors.New("down")}
	s := newSearch(nil, ok, bad)
	page, err := s.Search(context.Background(), SearchParams{Sources: []string{"ok", "bad"}, MaxAge: "any"})
	if err != nil || page.Total != 1 || page.HasMore {
		t.Fatalf("search = total %d hasMore %v, %v (a failed board stops for this search)", page.Total, page.HasMore, err)
	}
	for _, st := range page.Sources {
		if st.Board.ID == "bad" && st.Error != "Unavailable right now" {
			t.Errorf("bad board status = %+v", st)
		}
	}
	if _, err := s.Search(context.Background(), SearchParams{Sources: []string{"zzz"}}); !errors.Is(err, ErrNoValidSources) {
		t.Errorf("err = %v, want ErrNoValidSources", err)
	}
}

func TestRepostDetectedAfterBoardDropsOldListing(t *testing.T) {
	history := newMemHistory()
	base := func(id string, posted time.Time) domain.Job {
		return mkJob("a", 1, func(j *domain.Job) {
			j.ID, j.Title, j.Company, j.URL, j.PostedAt = id, "Senior Software Engineer", "Acme", "https://a.example/"+id, posted
		})
	}
	src := &fakeSource{id: "a", jobs: []domain.Job{base("first", daysAgo(20))}}
	before, _ := newSearch(history, src).Search(context.Background(), SearchParams{Sources: []string{"a"}, MaxAge: "any"})
	if before.Jobs[0].RepostCount != 0 {
		t.Fatal("no repost yet")
	}
	src.jobs = []domain.Job{base("second", daysAgo(1))}
	after, _ := newSearch(history, src).Search(context.Background(), SearchParams{Sources: []string{"a"}, MaxAge: "any"})
	if len(after.Jobs) != 1 || after.Jobs[0].ID != "second" || after.Jobs[0].RepostCount != 1 ||
		!after.Jobs[0].LastRepostedAt.Equal(daysAgo(1)) {
		t.Errorf("after = %+v", after.Jobs)
	}
}

func TestCollapseKeepsNoCompanyJobsApart(t *testing.T) {
	jobs := []domain.Job{
		mkJob("a", 1, func(j *domain.Job) { j.Company = "" }),
		mkJob("a", 2, func(j *domain.Job) { j.Company = ""; j.Title = "a engineer 1" }),
	}
	out := newSearch(nil).collapseReposts(context.Background(), jobs)
	if len(out) != 2 {
		t.Errorf("jobs without a company must not be merged by title; got %d", len(out))
	}
}

// evictingCache drops every value right after it is stored, as if the cache
// were cleared (Refresh) between the first fetch finishing and waiters reading it.
type evictingCache struct{ *memCache }

func (c evictingCache) Set(ctx context.Context, key string, v any, ttl time.Duration) error {
	if err := c.memCache.Set(ctx, key, v, ttl); err != nil {
		return err
	}
	_, err := c.memCache.Clear(ctx)
	return err
}

func TestWaitersRefetchWhenSharedResultWasCleared(t *testing.T) {
	src := &fakeSource{id: "a", jobs: many("a", 3), delay: 20 * time.Millisecond}
	m := newMemoizer(evictingCache{newMemCache()})
	var wg sync.WaitGroup
	results := make([]Batch, 4)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := m.do(context.Background(), "k", time.Minute, &results[i], func() time.Time { return now },
				func(ctx context.Context) error {
					batch, err := src.FetchBatch(ctx, "", "")
					results[i] = batch
					return err
				})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for i, r := range results {
		if len(r.Jobs) != 3 {
			t.Errorf("caller %d got %d jobs, want 3 (never an empty 'success')", i, len(r.Jobs))
		}
	}
}

func TestConcurrentFetchesShareOneCall(t *testing.T) {
	src := &fakeSource{id: "a", jobs: many("a", 3), delay: 20 * time.Millisecond}
	s := newSearch(nil, src)
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var dst Batch
			_, _, _ = s.fetchSource(context.Background(), src, "x", "", &dst)
		}()
	}
	wg.Wait()
	if n := src.calls.Load(); n != 1 {
		t.Errorf("FetchBatch called %d times, want 1", n)
	}
	if n, _ := s.ClearCache(context.Background()); n == 0 {
		t.Error("ClearCache should remove the cached response")
	}
}
