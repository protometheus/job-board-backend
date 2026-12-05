package boards

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// fakeFetcher serves canned bodies by host and records every URL requested.
type fakeFetcher struct {
	bodies map[string]func(rawURL string) string
	urls   []string
}

func (f *fakeFetcher) Get(_ context.Context, rawURL, _ string, _ int64) ([]byte, error) {
	f.urls = append(f.urls, rawURL)
	u, _ := url.Parse(rawURL)
	if body, ok := f.bodies[u.Hostname()]; ok {
		return []byte(body(rawURL)), nil
	}
	return nil, errors.New("no fixture for " + u.Hostname())
}

func static(s string) func(string) string { return func(string) string { return s } }

func byID(t *testing.T, f Fetcher, id string) *provider {
	t.Helper()
	for _, src := range All(f) {
		if src.Board().ID == id {
			return src.(*provider)
		}
	}
	t.Fatalf("no provider %q", id)
	return nil
}

func rss(items ...string) string {
	return `<?xml version="1.0"?><rss xmlns:dc="http://purl.org/dc/elements/1.1/" ` +
		`xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:atom="http://www.w3.org/2005/Atom"><channel>` +
		`<item>` + strings.Join(items, `</item><item>`) + `</item></channel></rss>`
}

// fetchBatch fetches one batch of board id from f.
func fetchBatch(t *testing.T, f Fetcher, id, keywords, cursor string) usecase.Batch {
	t.Helper()
	b, err := byID(t, f, id).FetchBatch(context.Background(), keywords, cursor)
	if err != nil {
		t.Fatalf("%s batch %q: %v", id, cursor, err)
	}
	return b
}

func TestBoardsAllHostsAllowlisted(t *testing.T) {
	sources := All(nil)
	if len(sources) != 5 {
		t.Fatalf("got %d boards, want 5", len(sources))
	}
	seen := map[string]bool{}
	for _, src := range sources {
		id := src.Board().ID
		if seen[id] {
			t.Errorf("duplicate board id %q", id)
		}
		seen[id] = true
		f := &fakeFetcher{bodies: map[string]func(string) string{}}
		for host := range AllowedHosts {
			f.bodies[host] = static(`{"jobs":[],"hits":[],"children":[]}`)
		}
		// Walk every batch the board offers.
		cursor := ""
		for range 10 {
			b, _ := byID(t, f, id).FetchBatch(context.Background(), "x", cursor)
			if cursor = b.Next; cursor == "" {
				break
			}
		}
		for _, raw := range f.urls {
			u, _ := url.Parse(raw)
			if u.Scheme != "https" || !AllowedHosts[u.Hostname()] {
				t.Errorf("%s requested non-allowlisted %s", id, raw)
			}
		}
	}
}

func TestClientRefusesNonAllowlistedHosts(t *testing.T) {
	c := NewClient(0)
	for _, raw := range []string{"https://evil.example/x", "http://remoteok.com/api", "file:///etc/passwd", "https://remoteok.com/%zz", "::not a url"} {
		if _, err := c.Get(context.Background(), raw, "*/*", 10); err == nil {
			t.Errorf("Get(%q) should be refused", raw)
		}
	}
}

func TestSanitizing(t *testing.T) {
	if got := cleanText("<p>A&amp;B</p><p>it&#39;s&hellip;</p>", 300); got != "A&B it's…" {
		t.Errorf("cleanText = %q", got)
	}
	html := `<h3>About</h3><p>We&rsquo;re hiring.</p><ul><li>One</li><li>Two</li></ul><script>evil()</script><img src=x onerror=alert(1)>`
	if got := htmlToText(html); got != "About\n\nWe’re hiring.\n\n• One\n• Two" {
		t.Errorf("htmlToText = %q", got)
	}
	for _, bad := range []string{"javascript:alert(1)", "http://insecure.example", "not a url", ""} {
		if safeURL(bad) != "" {
			t.Errorf("safeURL(%q) should be rejected", bad)
		}
	}
	if !parseTime("2026-11-25T11:26:35").Equal(parseTime("2026-11-25T11:26:35Z")) {
		t.Error("ISO without a zone should be UTC")
	}
	if parseTime("Mon, 30 Nov 2026 15:04:05 +0000").IsZero() || !parseTime("nonsense").IsZero() {
		t.Error("RFC 822 dates should parse; junk should not")
	}
	if got := formatSalary(100000, 150000, "", "annual"); got != "$100K – $150K/yr" {
		t.Errorf("formatSalary = %q", got)
	}
	if got := formatSalary(75, 95, "", "hourly"); got != "$75 – $95/hr" {
		t.Errorf("formatSalary = %q", got)
	}
	// Implausible US-dollar amounts for the period are data errors: no salary, so "Salary listed" leaves the job out.
	for _, c := range []struct {
		lo, hi   float64
		currency string
		period   string
		want     string
	}{
		{960, 1000, "", "annual", ""},
		{960, 120000, "USD", "annual", ""},
		{0, 5000, "", "yearly", ""},
		{50, 60, "", "monthly", ""},
		{2, 3, "", "hourly", ""},
		{120000, 150000, "USD", "annual", "$120K – $150K/yr"},
		{13000, 15000, "", "monthly", "$13K – $15K/mo"},
		{960, 1000, "EUR", "annual", "EUR 960 – EUR 1K/yr"}, // other currencies aren't judged
	} {
		if got := formatSalary(c.lo, c.hi, c.currency, c.period); got != c.want {
			t.Errorf("formatSalary(%v, %v, %q, %q) = %q, want %q", c.lo, c.hi, c.currency, c.period, got, c.want)
		}
	}
}

func TestRemoteOKIsOneBatch(t *testing.T) {
	f := &fakeFetcher{bodies: map[string]func(string) string{
		"remoteok.com": static(`[{"legal":"terms"},{"id":"9","position":"Engineer","company":"Co","location":"",
			"date":"2026-11-30T03:40:43+00:00","salary_min":100000,"salary_max":150000,"tags":["js"],
			"url":"https://remoteOK.com/remote-jobs/x"}]`),
	}}
	b := fetchBatch(t, f, "remoteok", "", "")
	if len(b.Jobs) != 1 || b.Next != "" || b.Jobs[0].Location != "Worldwide" || b.Jobs[0].Salary != "$100K – $150K/yr" {
		t.Errorf("remoteok = %+v", b)
	}
	if _, err := byID(t, f, "remoteok").FetchBatch(context.Background(), "", "1"); err == nil {
		t.Error("a single-batch board must refuse a cursor")
	}
}

func TestHimalayasReadsOnePagePerBatch(t *testing.T) {
	page := func(n int) string {
		items := make([]string, n)
		for i := range items {
			items[i] = `{"guid":"https://himalayas.app/companies/c/jobs/` + string(rune('a'+i)) + `","title":"T","companyName":"C",` +
				`"locationRestrictions":["Canada","United States"],"pubDate":1795109232,"minSalary":75,"maxSalary":95,"salaryPeriod":"hourly"}`
		}
		return `{"jobs":[` + strings.Join(items, ",") + `]}`
	}
	f := &fakeFetcher{bodies: map[string]func(string) string{"himalayas.app": func(raw string) string {
		if u, _ := url.Parse(raw); u.Query().Get("page") == "1" {
			return page(20)
		}
		return page(3)
	}}}
	b := fetchBatch(t, f, "himalayas", "x", "")
	if len(f.urls) != 1 || len(b.Jobs) != 20 || b.Next != "2" || b.Jobs[0].Location != "Canada, United States" || b.Jobs[0].Salary != "$75 – $95/hr" {
		t.Fatalf("himalayas page 1: %d urls, %d jobs, next %q", len(f.urls), len(b.Jobs), b.Next)
	}
	b = fetchBatch(t, f, "himalayas", "x", b.Next)
	if u, _ := url.Parse(f.urls[1]); u.Query().Get("page") != "2" || u.Query().Get("country") != "US" {
		t.Errorf("himalayas page 2 URL = %s", f.urls[1])
	}
	if len(b.Jobs) != 3 || b.Next != "" {
		t.Errorf("a short page is the last: %d jobs, next %q", len(b.Jobs), b.Next)
	}
	for _, bad := range []string{"0", "x", "-1"} {
		if _, err := byID(t, f, "himalayas").FetchBatch(context.Background(), "", bad); err == nil {
			t.Errorf("cursor %q should be refused", bad)
		}
	}
}

func TestJobicyReadsOneIndustryPerBatch(t *testing.T) {
	f := &fakeFetcher{bodies: map[string]func(string) string{"jobicy.com": static(`{"jobs":[{"id":5,"url":"https://jobicy.com/jobs/5",
		"jobTitle":"AI Eng","companyName":"Arize","jobGeo":"USA","pubDate":"2026-11-30T17:16:48+00:00","jobIndustry":["Software"],
		"jobDescription":"<p>Full text</p>"}]}`)}}
	cursor, industries := "", []string{}
	for i := 0; ; i++ {
		b := fetchBatch(t, f, "jobicy", "ai", cursor)
		u, _ := url.Parse(f.urls[i])
		q := u.Query()
		if q.Get("geo") != "usa" || q.Get("count") != "100" || q.Get("tag") != "ai" {
			t.Errorf("jobicy query = %s", u.RawQuery)
		}
		industries = append(industries, q.Get("industry"))
		if len(b.Jobs) != 1 || b.Jobs[0].Description != "Full text" {
			t.Errorf("jobicy = %+v", b.Jobs)
		}
		if cursor = b.Next; cursor == "" {
			break
		}
	}
	if strings.Join(industries, ",") != strings.Join(jobicyIndustries, ",") {
		t.Errorf("industries read = %v", industries)
	}
	if _, err := byID(t, f, "jobicy").FetchBatch(context.Background(), "", "4"); err == nil {
		t.Error("a cursor past the last industry should be refused")
	}
}

func TestRSSKeepsLinksDespiteAtomLink(t *testing.T) {
	// Regression: <link> must survive (HTML auto-close would drop it), and an
	// empty <atom:link/> in the same item must not override it.
	items, err := parseRSS([]byte(rss(`<title>Acme Inc: Senior Backend Engineer</title><atom:link href="x" rel="self"/>` +
		`<link>https://weworkremotely.com/remote-jobs/acme</link><region>USA Only</region>` +
		`<description>&lt;p&gt;Build &amp;amp; ship.&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Go&lt;/li&gt;&lt;/ul&gt;</description>` +
		`<pubDate>Mon, 30 Nov 2026 15:04:05 +0000</pubDate><skills>Go, Postgres and AWS</skills><category>Programming</category>`)))
	if err != nil || len(items) != 1 || items[0].Link() != "https://weworkremotely.com/remote-jobs/acme" {
		t.Fatalf("parseRSS = %+v, %v", items, err)
	}
	f := &fakeFetcher{bodies: map[string]func(string) string{"weworkremotely.com": static(rss(
		`<title>Acme Inc: Senior Backend Engineer</title><link>https://weworkremotely.com/remote-jobs/acme</link>` +
			`<region>USA Only</region><pubDate>Mon, 30 Nov 2026 15:04:05 +0000</pubDate><skills>Go, Postgres and AWS</skills>` +
			`<category>Programming</category><description>&lt;p&gt;Build &amp;amp; ship.&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Go&lt;/li&gt;&lt;/ul&gt;</description>`))}}
	b := fetchBatch(t, f, "weworkremotely", "", "")
	if len(b.Jobs) != 1 || b.Next != "1" || f.urls[0] != weWorkRemotelyFeeds[0] {
		t.Fatalf("wwr first batch = %+v from %v", b, f.urls)
	}
	j := b.Jobs[0]
	if j.Company != "Acme Inc" || j.Title != "Senior Backend Engineer" || j.Location != "USA Only" ||
		strings.Join(j.Tags, "|") != "Programming|Go|Postgres|AWS" || j.Description != "Build & ship.\n\n• Go" {
		t.Errorf("wwr job = %+v", j)
	}
	last := fetchBatch(t, f, "weworkremotely", "", strconv.Itoa(len(weWorkRemotelyFeeds)-1))
	if last.Next != "" || f.urls[1] != weWorkRemotelyFeeds[len(weWorkRemotelyFeeds)-1] {
		t.Errorf("the last category feed ends the board: next %q, url %s", last.Next, f.urls[1])
	}
}

func TestHackerNews(t *testing.T) {
	f := &fakeFetcher{bodies: map[string]func(string) string{"hn.algolia.com": func(raw string) string {
		if strings.Contains(raw, "/search_by_date") {
			return `{"hits":[{"title":"Ask HN: Who is hiring? (November 2026)","objectID":"123"}]}`
		}
		return `{"children":[{"id":1,"created_at":"2026-11-02T16:05:00Z","text":"Synteq | Growth Lead &amp; Systems Administrator | Austin, TX | REMOTE (US) | Full-time<p>We run hardware."},
			{"id":2,"created_at":"2026-11-02T16:06:00Z","text":null}]}`
	}}}
	b := fetchBatch(t, f, "hackernews", "", "")
	if len(b.Jobs) != 1 || b.Next != "" {
		t.Fatalf("hn = %+v", b)
	}
	j := b.Jobs[0]
	if j.Company != "Synteq" || j.Title != "Growth Lead & Systems Administrator" || j.Location != "Austin, TX, REMOTE (US)" ||
		j.WorkplaceType != "Remote" || j.URL != "https://news.ycombinator.com/item?id=1" {
		t.Errorf("hn job = %+v", j)
	}

	h, ok := parseHiringLine("Shepherd (Series B) | ONSITE | San Francisco, CA")
	if !ok || h.Company != "Shepherd" || h.Title != "" || h.WorkplaceType != "On-site" {
		t.Errorf("parseHiringLine = %+v", h)
	}
	if _, ok := parseHiringLine("No pipes here at all"); ok {
		t.Error("a line without pipes is not a hiring line")
	}
}
