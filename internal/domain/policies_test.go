package domain

import (
	"testing"
	"time"
)

func TestIsUSLocation(t *testing.T) {
	yes := []string{"USA", "USA Only", "US Only", "United States", "Canada, United States", "Canada,  USA", "North America",
		"Americas, LATAM, Canada, USA timezones", "U.S.", "Maine", "Austin, TX", "New York", "San Francisco",
		"Remote - California", "Seattle, WA"}
	no := []string{"Worldwide", "Anywhere in the World", "Latin America", "Latin America Only", "South America", "UK Only",
		"Europe", "Australia", "Russia", "Belarus", "", "London, Greater London", "Paris, France", "Mexico",
		"Join in, or not", "Toronto, ON"}
	for _, loc := range yes {
		if !IsUSLocation(loc) {
			t.Errorf("IsUSLocation(%q) = false, want true", loc)
		}
	}
	for _, loc := range no {
		if IsUSLocation(loc) {
			t.Errorf("IsUSLocation(%q) = true, want false", loc)
		}
	}
}

func TestIsNationwideUS(t *testing.T) {
	for _, loc := range []string{"USA Only", "US Only", "United States", "Canada,  USA", "Americas, LATAM, Canada, USA timezones"} {
		if !IsNationwideUS(loc) {
			t.Errorf("IsNationwideUS(%q) = false", loc)
		}
	}
	for _, loc := range []string{"Austin, TX, USA", "New York, NY", "Worldwide", "UK Only"} {
		if IsNationwideUS(loc) {
			t.Errorf("IsNationwideUS(%q) = true", loc)
		}
	}
}

func TestInferUSLocation(t *testing.T) {
	cases := map[string]string{
		"This role is Remote (US only). Apply now.":    "Remote (US only)",
		"Location: Austin, TX\nAbout us":               "Austin, TX",
		"We are a US-based team.":                      "US-based",
		"Candidates must reside in the United States.": "United States",
		"Join us from anywhere in the world!":          "",
		"Location: Berlin, Germany":                    "",
		"":                                             "",
	}
	for text, want := range cases {
		if got := InferUSLocation(text); got != want {
			t.Errorf("InferUSLocation(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestIsRemoteFriendly(t *testing.T) {
	cases := []struct {
		wt, title string
		want      bool
	}{
		{"Remote", "Dev", true}, {"Hybrid", "Dev", true}, {"On-site", "Dev", false},
		{"Remote", "Dev (In-office)", false}, {"Remote", "Dev (Onsite or Remote)", true},
	}
	for _, c := range cases {
		if got := IsRemoteFriendly(Job{WorkplaceType: c.wt, Title: c.title}); got != c.want {
			t.Errorf("IsRemoteFriendly(%q, %q) = %v", c.wt, c.title, got)
		}
	}
}

func TestMatchesLocation(t *testing.T) {
	at := func(loc string) Job { return Job{Location: loc, WorkplaceType: "Remote"} }
	cases := []struct {
		loc, query string
		want       bool
	}{
		{"United States", "USA", true},
		{"San Francisco, CA, USA", "san francisco", true},
		{"Austin, TX, USA", "California", false},
		{"USA Only", "California", true}, // nationwide remote job is open to California
		{"Canada, United States", "Ohio", true},
		{"USA Only", "remote", true},
	}
	for _, c := range cases {
		if got := MatchesLocation(at(c.loc), c.query); got != c.want {
			t.Errorf("MatchesLocation(%q, %q) = %v", c.loc, c.query, got)
		}
	}
}

func TestIsTechJob(t *testing.T) {
	excluded := []string{"Director of Chemical Engineering", "Mechanical Engineer", "Senior Civil Engineer",
		"Electrical Engineering Manager", "HVAC Technician", "Process Engineer II", "Project Engineer - Data Center",
		"Quality Assurance Technician", "Pharmacy Technician", "Field Service Engineer", "Civil Structural Forensic Engineer",
		"Civil/Structural Forensic Engineering", "Electrical Systems Engineer", "Professional Engineer Civil",
		"Underground Transmission Engineer - U.S. Remote", "Engineer - Mechanical", "Enterprise Account Executive",
		"Customer Success Manager", "Senior Technical Recruiter (Contract)", "Senior Workers’ Compensation Claims Specialist",
		"Business Development Manager (Sponsorship)", "Product Marketing Manager", "Registered Nurse - Remote",
		"Emergency Physician - AI Trainer", "AI Content Reviewer, Video Annotation",
		"Cost Manager / Quantity Surveyor - Data Center Construction"}
	kept := []string{"Senior Software Engineer", "Software Engineer, Claims Platform", "Staff Backend Developer",
		"Data Scientist", "Machine Learning Platform Engineer", "Site Reliability Engineer", "DevOps Engineer",
		"Security Engineer (Senior / Staff)", "Senior Product Designer, Mobile", "Product Manager, Payments",
		"Firmware Engineer", "FPGA Engineer", "IT Support Specialist", "Solutions Architect",
		"Customer Success Engineer, Advisory", "Senior/Staff Java Engineers, Account Executive", "QA Automation Engineer",
		"Python Developer - AI Trainer", "Process Automation Software Engineer", "Energy Data Engineer",
		"Manufacturing Systems Developer", "Software Engineer, Distribution Platform"}
	for _, title := range excluded {
		if IsTechJob(Job{Title: title}) {
			t.Errorf("IsTechJob(%q) = true, want false", title)
		}
	}
	for _, title := range kept {
		if !IsTechJob(Job{Title: title}) {
			t.Errorf("IsTechJob(%q) = false, want true", title)
		}
	}
	// Only board category tags (not skill tags) rescue an ambiguous title.
	if !IsTechJob(Job{Title: "Member of Staff", Tags: []string{"Programming"}}) {
		t.Error("category tag should count")
	}
	if IsTechJob(Job{Title: "Content Creator - YouTube", Tags: []string{"ai", "python"}}) {
		t.Error("skill tags should not count")
	}
}

func job(title, searchText string, tags ...string) Job {
	return Job{Title: title, SearchText: searchText, Tags: tags}
}

func score(q string, j Job) int { return Relevance(j, BuildQuery(q)) }

func TestRelevance(t *testing.T) {
	t.Run("whole words with suffixes", func(t *testing.T) {
		if score("engineer", job("VP, Software Engineering", "vp, software engineering")) == 0 {
			t.Error("engineer should match engineering")
		}
		if score("java", job("JavaScript Developer", "javascript developer")) != 0 {
			t.Error("java must not match javascript")
		}
		if score("java", job("Senior Java Developer", "senior java developer")) == 0 {
			t.Error("java should match Java")
		}
	})
	t.Run("synonyms", func(t *testing.T) {
		if score("software engineer", job("Senior Software Developer", "senior software developer")) == 0 ||
			score("frontend developer", job("Front-End Engineer", "front-end engineer")) == 0 ||
			score("machine learning", job("ML Engineer", "ml engineer")) == 0 {
			t.Error("synonyms should match")
		}
		got := Tokenize("Senior Machine Learning Engineer")
		if len(got) != 3 || got[0] != "machine learning" || got[1] != "senior" || got[2] != "engineer" {
			t.Errorf("Tokenize = %v", got)
		}
	})
	t.Run("seniority is a bonus and filler is ignored", func(t *testing.T) {
		plain, senior := job("Software Engineer", "software engineer"), job("Senior Software Engineer", "senior software engineer")
		if score("senior software engineer", plain) == 0 || score("senior software engineer", senior) <= score("senior software engineer", plain) {
			t.Error("seniority should be a bonus, not a requirement")
		}
		if score("remote software engineer jobs", plain) == 0 {
			t.Error("filler words should be ignored")
		}
	})
	t.Run("multi-term queries need a title match", func(t *testing.T) {
		if score("software engineer", job("Product Designer", "product designer we build software with great engineers")) != 0 {
			t.Error("description-only matches must not count")
		}
		if score("software engineer", job("Sales Engineer", "sales engineer for our software platform")) == 0 {
			t.Error("one term in the title + the other anywhere should match")
		}
	})
	t.Run("single-term outside the title needs a tag or repeated mention", func(t *testing.T) {
		if score("python", job("Backend Engineer", "backend engineer we sometimes use python")) != 0 {
			t.Error("a single passing mention must not count")
		}
		if score("python", job("Backend Engineer", "backend engineer python services, python tooling")) == 0 {
			t.Error("two mentions should count")
		}
		if score("python", job("Backend Engineer", "backend engineer python", "python")) == 0 {
			t.Error("a tag should count")
		}
	})
	t.Run("exact phrase ranks highest", func(t *testing.T) {
		if score("software engineer", job("Staff Software Engineer", "staff software engineer")) <=
			score("software engineer", job("Engineer, Software Platform", "engineer, software platform")) {
			t.Error("exact phrase should outrank scattered terms")
		}
	})
}

func TestRepostsAndAge(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ago := func(d float64) time.Time { return now.Add(-time.Duration(d * float64(24*time.Hour))) }

	if got := RepostKey(Job{Title: "Sr. Engineer (Remote)", Company: "ACME, Inc."}); got != "sr engineer remote|acme inc" {
		t.Errorf("RepostKey = %q", got)
	}
	if RepostKey(Job{Title: "Product Manager"}) != "" {
		t.Error("no company → no key")
	}
	if n, _ := SummarizePosts([]time.Time{ago(1), ago(2)}); n != 0 {
		t.Error("one day apart is a cross-listing, not a repost")
	}
	if n, last := SummarizePosts([]time.Time{ago(30), ago(15), ago(1), ago(1.5)}); n != 2 || !last.Equal(ago(1)) {
		t.Errorf("SummarizePosts = %d, %v", n, last)
	}

	month := MaxAgeOptions["30"]
	if _, near, _ := Age(Job{PostedAt: ago(25)}, now, month); !near {
		t.Error("25 days is near a 30-day limit")
	}
	if _, near, _ := Age(Job{PostedAt: ago(19)}, now, month); near {
		t.Error("19 days is not near a 30-day limit")
	}
	if WithinMaxAge(Job{}, now, month) || !WithinMaxAge(Job{}, now, nil) {
		t.Error("undated jobs pass only 'any'")
	}
	if WithinMaxAge(Job{PostedAt: ago(31)}, now, month) || !WithinMaxAge(Job{PostedAt: ago(29.5)}, now, month) {
		t.Error("age filter boundary wrong")
	}
}
