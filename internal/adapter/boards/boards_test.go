package boards

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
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
	return `<?xml version="1.0"?><rss xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:job="https://larajobs.com" ` +
		`xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:atom="http://www.w3.org/2005/Atom"><channel>` +
		`<item>` + strings.Join(items, `</item><item>`) + `</item></channel></rss>`
}

func TestFifteenBoardsAllHostsAllowlisted(t *testing.T) {
	sources := All(nil)
	if len(sources) != 15 {
		t.Fatalf("got %d boards, want 15", len(sources))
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
		_, _ = byID(t, f, id).FetchJobs(context.Background(), "x")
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
	for _, raw := range []string{"https://evil.example/x", "http://remotive.com/api", "file:///etc/passwd", "https://remotive.com/%zz", "::not a url"} {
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
}

func TestRemotiveAndRemoteOK(t *testing.T) {
	f := &fakeFetcher{bodies: map[string]func(string) string{
		"remotive.com": static(`{"jobs":[{"id":1,"url":"https://remotive.com/remote-jobs/x","title":"Dev &amp; Ops",
			"company_name":"Acme ","candidate_required_location":"USA","publication_date":"2026-11-25T11:26:35",
			"salary":"$100k","tags":["go"],"description":"<p>Hi</p>"}]}`),
		"remoteok.com": static(`[{"legal":"terms"},{"id":"9","position":"Engineer","company":"Co","location":"",
			"date":"2026-11-30T03:40:43+00:00","salary_min":100000,"salary_max":150000,"tags":["js"],
			"url":"https://remoteOK.com/remote-jobs/x"}]`),
	}}
	jobs, err := byID(t, f, "remotive").FetchJobs(context.Background(), "go dev")
	if err != nil || len(jobs) != 1 {
		t.Fatalf("remotive: %v %v", jobs, err)
	}
	if u, _ := url.Parse(f.urls[0]); u.Query().Get("search") != "go dev" {
		t.Errorf("remotive search param = %q", u.Query().Get("search"))
	}
	j := jobs[0]
	if j.ID != "remotive:1" || j.Title != "Dev & Ops" || j.Company != "Acme" || j.PostedAt.Format("2006-01-02T15:04:05Z07:00") != "2026-11-25T11:26:35Z" {
		t.Errorf("remotive job = %+v", j)
	}

	jobs, _ = byID(t, f, "remoteok").FetchJobs(context.Background(), "")
	if len(jobs) != 1 || jobs[0].Location != "Worldwide" || jobs[0].Salary != "$100K – $150K/yr" {
		t.Errorf("remoteok = %+v", jobs)
	}
}

func TestHimalayasPaginatesAndJobicyAsksForUS(t *testing.T) {
	page := func(n int) string {
		items := make([]string, n)
		for i := range items {
			items[i] = `{"guid":"https://himalayas.app/companies/c/jobs/` + string(rune('a'+i)) + `","title":"T","companyName":"C",` +
				`"locationRestrictions":["Canada","United States"],"pubDate":1795109232,"minSalary":75,"maxSalary":95,"salaryPeriod":"hourly"}`
		}
		return `{"jobs":[` + strings.Join(items, ",") + `]}`
	}
	f := &fakeFetcher{bodies: map[string]func(string) string{
		"himalayas.app": func(raw string) string {
			if u, _ := url.Parse(raw); u.Query().Get("page") == "1" {
				return page(20)
			}
			return page(3)
		},
		"jobicy.com": static(`{"jobs":[{"id":5,"url":"https://jobicy.com/jobs/5","jobTitle":"AI Eng","companyName":"Arize",
			"jobGeo":"USA","pubDate":"2026-11-30T17:16:48+00:00","jobIndustry":["Software"],"jobDescription":"<p>Full text</p>"}]}`),
	}}
	jobs, _ := byID(t, f, "himalayas").FetchJobs(context.Background(), "x")
	if len(f.urls) != 2 || len(jobs) != 23 || jobs[0].Location != "Canada, United States" || jobs[0].Salary != "$75 – $95/hr" {
		t.Errorf("himalayas: %d urls, %d jobs, %+v", len(f.urls), len(jobs), jobs[0])
	}
	jobs, _ = byID(t, f, "jobicy").FetchJobs(context.Background(), "ai")
	if u, _ := url.Parse(f.urls[len(f.urls)-1]); u.Query().Get("geo") != "usa" {
		t.Error("jobicy should ask for US jobs")
	}
	if len(jobs) != 1 || jobs[0].Description != "Full text" {
		t.Errorf("jobicy = %+v", jobs)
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
	jobs, _ := byID(t, f, "weworkremotely").FetchJobs(context.Background(), "")
	if len(jobs) != 1 {
		t.Fatalf("wwr jobs = %+v", jobs)
	}
	j := jobs[0]
	if j.Company != "Acme Inc" || j.Title != "Senior Backend Engineer" || j.Location != "USA Only" ||
		strings.Join(j.Tags, "|") != "Programming|Go|Postgres|AWS" || j.Description != "Build & ship.\n\n• Go" {
		t.Errorf("wwr job = %+v", j)
	}
}

func TestRSSBoardsMapTheirFields(t *testing.T) {
	f := &fakeFetcher{bodies: map[string]func(string) string{
		"jobspresso.co": static(rss(`<title>Senior Engineer</title><link>https://jobspresso.co/job/x/</link>` +
			`<dc:creator><![CDATA[Brighterway<br>⚲&nbsp;United States]]></dc:creator><pubDate>Mon, 30 Nov 2026 20:19:27 +0000</pubDate>` +
			`<description><![CDATA[<p>Build things.</p>]]></description>`)),
		"remotefirstjobs.com": static(rss(`<title>Platform Engineer at Acme</title><link>https://remotefirstjobs.com/a</link>`+
			`<guid>a</guid><pubDate>Mon, 30 Nov 2026 20:19:04 +0000</pubDate><description>&lt;p&gt;Remote (US only). Build infra.&lt;/p&gt;</description>`,
			`<title>Analyst at Beta</title><link>https://remotefirstjobs.com/b</link><guid>b</guid>`+
				`<pubDate>Mon, 30 Nov 2026 20:19:04 +0000</pubDate><description>&lt;p&gt;Join us from anywhere!&lt;/p&gt;</description>`)),
		"larajobs.com": static(rss(`<title>Senior Developer</title><link>https://larajobs.com/job/1</link>` +
			`<pubDate>Wed, 25 Nov 2026 18:32:27 +0000</pubDate><job:location>Remote, USA</job:location><job:company>Acme</job:company>` +
			`<job:salary>$120k</job:salary><job:tags>php,vue</job:tags>`)),
		"dribbble.com": static(rss(`<title>Anchour is hiring for a position of Senior UI Designer in Maine</title>` +
			`<link>https://dribbble.com/jobs/1</link><pubDate>Mon, 30 Nov 2026 14:51:21 -0500</pubDate>` +
			`<description>&lt;p&gt;This is a remote-friendly role.&lt;/p&gt;</description>`)),
	}}
	ctx := context.Background()

	jp, _ := byID(t, f, "jobspresso").FetchJobs(ctx, "")
	if len(jp) != 1 || jp[0].Company != "Brighterway" || jp[0].Location != "United States" || jp[0].Description != "Build things." {
		t.Errorf("jobspresso = %+v", jp)
	}
	rf, _ := byID(t, f, "remotefirstjobs").FetchJobs(ctx, "")
	if len(rf) != 2 || rf[0].Title != "Platform Engineer" || rf[0].Company != "Acme" || !strings.Contains(rf[0].Location, "Remote (US only)") || rf[1].Location != "" {
		t.Errorf("remotefirstjobs = %+v", rf)
	}
	lj, _ := byID(t, f, "larajobs").FetchJobs(ctx, "")
	if len(lj) != 1 || lj[0].Location != "Remote, USA" || lj[0].WorkplaceType != "Remote" || strings.Join(lj[0].Tags, ",") != "Laravel,php,vue" {
		t.Errorf("larajobs = %+v", lj)
	}
	dr, _ := byID(t, f, "dribbble").FetchJobs(ctx, "")
	if len(dr) != 1 || dr[0].Company != "Anchour" || dr[0].Title != "Senior UI Designer" || dr[0].Location != "Maine" || dr[0].WorkplaceType != "Remote" {
		t.Errorf("dribbble = %+v", dr)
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
	jobs, err := byID(t, f, "hackernews").FetchJobs(context.Background(), "")
	if err != nil || len(jobs) != 1 {
		t.Fatalf("hn = %+v, %v", jobs, err)
	}
	j := jobs[0]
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
