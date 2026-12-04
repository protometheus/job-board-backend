package boards

import "testing"

func TestSalaryFromText(t *testing.T) {
	cases := map[string]string{
		"Pay: $120,000 - $150,000 per year.":    "$120K – $150K/yr",
		"Salary range $120k–$150k + equity":     "$120K – $150K/yr",
		"Comp: $150-180K base":                  "$150K – $180K/yr",
		"USD 130,000 to 160,000 annually":       "$130K – $160K/yr",
		"Rate: $60 - $80/hr, contract":          "$60 – $80/hr",
		"$55-$70 per hour":                      "$55 – $70/hr",
		"We raised $20M from top VCs":           "",
		"Bonus of $5,000 - $10,000 on signing":  "",
		"Team of 10 - 20 engineers":             "",
		"$20M - $40M ARR, salary $140k - $170k": "$140K – $170K/yr",
		"No pay info here":                      "",
	}
	for in, want := range cases {
		if got := salaryFromText(in); got != want {
			t.Errorf("salaryFromText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewJobFallsBackToDescriptionSalary(t *testing.T) {
	board := remoteOK().board
	raw := rawJob{ID: "1", Title: "Engineer", URL: "https://example.com/j/1", Description: "<p>Salary: $100,000 - $130,000</p>"}
	if j, ok := newJob(board, raw); !ok || j.Salary != "$100K – $130K/yr" {
		t.Errorf("salary = %q, ok = %v", j.Salary, ok)
	}
	raw.Salary = "$90K/yr"
	if j, _ := newJob(board, raw); j.Salary != "$90K/yr" {
		t.Errorf("structured salary should win, got %q", j.Salary)
	}
}
