package boards

import "testing"

func TestApplyURLFrom(t *testing.T) {
	cases := map[string]string{
		// HN escapes slashes in hrefs.
		`Apply: <a href="https:&#x2F;&#x2F;jobs.lever.co&#x2F;acme&#x2F;123">jobs.lever.co/acme/...</a>`: "https://jobs.lever.co/acme/123",
		`See https://acme.com/privacy. Apply at https://boards.greenhouse.io/acme/jobs/42.`:              "https://boards.greenhouse.io/acme/jobs/42",
		`<a href="https://acme.applytojob.com/apply/xyz">Apply</a>`:                                      "https://acme.applytojob.com/apply/xyz",
		`Careers: https://jobs.lever.co/`:                                                                "",
		`Insecure http://jobs.lever.co/acme/1`:                                                           "",
		`Read https://www.celonis.com/careers/privacy-notice/`:                                           "",
	}
	for in, want := range cases {
		if got := applyURLFrom(in); got != want {
			t.Errorf("applyURLFrom(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewJobApplyURL(t *testing.T) {
	board := remoteOK().board
	raw := rawJob{ID: "1", Title: "Engineer", URL: "https://remoteok.com/j/1"}
	if j, _ := newJob(board, raw); j.ApplyURL != "https://remoteok.com/j/1" {
		t.Errorf("fallback to posting: got %q", j.ApplyURL)
	}
	raw.ApplyURL = "https://remoteok.com/l/1"
	if j, _ := newJob(board, raw); j.ApplyURL != "https://remoteok.com/l/1" {
		t.Errorf("board apply page: got %q", j.ApplyURL)
	}
	raw.Description = `<a href="https://jobs.ashbyhq.com/acme/9">Apply here</a>`
	if j, _ := newJob(board, raw); j.ApplyURL != "https://jobs.ashbyhq.com/acme/9" {
		t.Errorf("direct ATS link should win: got %q", j.ApplyURL)
	}
}
