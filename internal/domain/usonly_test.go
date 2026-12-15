package domain

import "testing"

func TestBareStateCodesAndCities(t *testing.T) {
	for _, loc := range []string{"TX", "Remote - NY", "Remote (WA)", "FL, Remote", "Houston", "REMOTE (London, SF)", "Stateside"} {
		if !IsUSLocation(loc) {
			t.Errorf("IsUSLocation(%q) = false, want true", loc)
		}
	}
	// Codes that are also countries, and ordinary words, never stand alone.
	for _, loc := range []string{"CA", "IN", "Remote - DE", "CO", "or remote", "Remote in Berlin"} {
		if IsUSLocation(loc) {
			t.Errorf("IsUSLocation(%q) = true, want false", loc)
		}
	}
}

func TestIsUSJob(t *testing.T) {
	cases := []struct {
		name, location, title, description string
		want                               bool
	}{
		{"location decides", "Austin, TX", "Dev", "Location: Berlin, Germany", true},
		{"a named foreign place beats the description", "Europe", "Dev", "You must reside in the United States.", false},
		{"worldwide alone", "Anywhere in the World", "Dev", "We build software.", false},
		{"continental travel", "", "Dev", "Some travel within the Continental US is expected.", true},
		{"citizenship", "Remote", "Dev", "This requires you to be a U.S. citizen.", true},
		{"work authorization", "Anywhere in the World", "Dev", "You must be authorized to work in the United States.", true},
		{"residency", "Remote", "Dev", "Candidates must be located in the United States or Canada.", true},
		{"remote US phrase", "Remote", "Dev", "This is a Remote (US) position.", true},
		{"location line", "", "Dev", "About us\nLocation: Fully Remote (US)", true},
		{"title", "Remote", "Engineer - U.S. Remote", "We build software.", true},
		{"pronoun us", "Remote", "Dev", "We work remote, us included.", false},
		{"negated", "Remote", "Dev", "You do not need to be authorized to work in the US.", false},
		{"foreign location line", "Remote", "Dev", "Location: Osaka, Japan\nUS work authorization required.", false},
		{"foreign first line", "", "Dev", "Acme | Engineer | Berlin\nUS work authorization required.", false},
		{"privacy notice is not a location", "Remote", "Dev",
			"Remote (US)\nIf you are based in British Columbia, our privacy policy applies.", true},
		{"pay sentence", "Anywhere in the World", "Dev",
			"Base salary: applicants who are located in the USA get $50,000.", false},
		{"hires outside the US", "Anywhere in the World", "Dev",
			"Location: Remote (US)\nApplicants outside the USA are paid by their local market.", false},
		{"remote in any country", "Remote", "Dev", "Remote (US)\nNo worries: you can work remotely in any country we are in.", false},
		{"applicants outside the US refused", "Remote", "Dev",
			"Remote (US)\nWe cannot consider applicants outside the US.", true},
		{"headquarters alone", "Anywhere in the World", "Dev", "Headquarters: Remote - US\nWe build software.", false},
		{"headquarters with a signal", "Anywhere in the World", "Dev",
			"Headquarters: California, USA, Remote\nBenefits include a 401(k) plan.", true},
		{"signal alone", "Anywhere in the World", "Dev", "Benefits include a 401(k) plan.", false},
		{"foreign headquarters", "Anywhere in the World", "Dev",
			"Headquarters: Remote - Canada\nUS employees get a 401(k) plan.", false},
	}
	for _, c := range cases {
		j := Job{Location: c.location, Title: c.title, Description: c.description}
		if got := IsUSJob(j); got != c.want {
			t.Errorf("%s: IsUSJob = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMatchesLocationFromClues(t *testing.T) {
	j := Job{Location: "Anywhere in the World", WorkplaceType: "Remote", Description: "You must reside in the United States."}
	if !MatchesLocation(j, "Ohio") {
		t.Error("a remote US job naming no place is open to any state")
	}
	j.WorkplaceType = "Hybrid"
	if MatchesLocation(j, "Ohio") {
		t.Error("a hybrid job naming no place matches no state")
	}
}
