// Command testsummary turns `go test -json` output into a short Markdown
// summary for the GitHub Actions job summary and the PR comment.
//
// Usage: go run ./tools/testsummary <test.json> <exit-code> <label>
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type event struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
}

type summary struct {
	total, passed, failed, skipped int
	failures                       []string
	elapsed                        float64
	parsed                         bool
}

func summarize(r io.Reader) summary {
	var s summary
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var e event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue // non-JSON lines (e.g. build errors) are reported via the exit code
		}
		s.parsed = true
		switch {
		case e.Test == "" && e.Action == "fail":
			s.failures = append(s.failures, e.Package+" (package failed: build error or panic)")
		case e.Test == "" && (e.Action == "pass" || e.Action == "fail"):
		case e.Action == "pass":
			s.total, s.passed = s.total+1, s.passed+1
		case e.Action == "fail":
			s.total, s.failed = s.total+1, s.failed+1
			s.failures = append(s.failures, e.Package+": "+e.Test)
		case e.Action == "skip" && e.Test != "":
			s.total, s.skipped = s.total+1, s.skipped+1
		}
		if e.Test == "" && (e.Action == "pass" || e.Action == "fail") {
			s.elapsed += e.Elapsed
		}
	}
	return s
}

func render(s summary, exitCode, label string) string {
	ok := exitCode == "0" && s.failed == 0 && s.total > 0 && len(s.failures) == 0
	var b strings.Builder
	icon, verdict := "✅", "all tests passed"
	if !ok {
		icon, verdict = "❌", "tests failed"
	}
	fmt.Fprintf(&b, "### %s %s: %s\n\n", icon, label, verdict)
	switch {
	case !s.parsed:
		b.WriteString("The test runner produced no results (it may have failed to build). See the job log.\n")
	case s.total == 0:
		b.WriteString("No tests were run.\n")
	default:
		b.WriteString("| Total | Passed | Failed | Skipped | Duration |\n| ----: | -----: | -----: | ------: | -------: |\n")
		fmt.Fprintf(&b, "| %d | %d | %d | %d | %.1f s |\n", s.total, s.passed, s.failed, s.skipped, s.elapsed)
	}
	if len(s.failures) > 0 {
		sort.Strings(s.failures)
		b.WriteString("\n<details open><summary>Failing tests</summary>\n\n")
		for i, f := range s.failures {
			if i == 20 {
				break
			}
			fmt.Fprintf(&b, "- `%s`\n", strings.ReplaceAll(f, "`", "'"))
		}
		b.WriteString("\n</details>\n")
	}
	return b.String()
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: testsummary <test.json> <exit-code> <label>")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Print(render(summary{}, "1", os.Args[3]))
		return
	}
	defer f.Close()
	fmt.Print(render(summarize(f), os.Args[2], os.Args[3]))
}
