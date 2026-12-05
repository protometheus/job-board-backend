package domain

import "testing"

func TestJobFilter(t *testing.T) {
	remote := Job{Title: "Senior Go Engineer", Company: "Acme", WorkplaceType: "Remote", Salary: "$150k"}
	hybrid := Job{Title: "Software Engineer", Company: "Globex", WorkplaceType: "Hybrid"}
	cases := []struct {
		name   string
		f      JobFilter
		remote bool
		hybrid bool
	}{
		{"zero value", JobFilter{}, true, true},
		{"fully remote", JobFilter{FullyRemote: true}, true, false},
		{"salary listed", JobFilter{SalaryListed: true}, true, false},
		{"senior", JobFilter{Levels: []string{"Senior"}}, true, false},
		{"no level word counts as mid", JobFilter{Levels: []string{"Mid"}}, false, true},
		{"exclude, any case", JobFilter{ExcludeCompanies: []string{" acme "}}, false, true},
	}
	for _, c := range cases {
		if got := c.f.Allows(remote); got != c.remote {
			t.Errorf("%s: remote job %v, want %v", c.name, got, c.remote)
		}
		if got := c.f.Allows(hybrid); got != c.hybrid {
			t.Errorf("%s: hybrid job %v, want %v", c.name, got, c.hybrid)
		}
	}
	if (JobFilter{FullyRemote: true}).Allows(Job{WorkplaceType: " hybrid "}) {
		t.Error("Hybrid is matched in any case")
	}
	if JobLevel(Job{Title: "Staff Engineer"}) != "Staff+" || JobLevel(Job{Title: "Intern, Data"}) != "Junior" {
		t.Error("levels come from the title")
	}
}
