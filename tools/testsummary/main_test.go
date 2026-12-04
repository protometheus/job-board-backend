package main

import (
	"strings"
	"testing"
)

const passing = `{"Action":"run","Package":"p","Test":"TestA"}
{"Action":"pass","Package":"p","Test":"TestA","Elapsed":0.01}
{"Action":"pass","Package":"p","Test":"TestB/sub","Elapsed":0.01}
{"Action":"skip","Package":"p","Test":"TestC"}
{"Action":"pass","Package":"p","Elapsed":0.5}`

func TestPassingRun(t *testing.T) {
	out := render(summarize(strings.NewReader(passing)), "0", "Go")
	if !strings.HasPrefix(out, "### ✅ Go: all tests passed") || !strings.Contains(out, "| 3 | 2 | 0 | 1 | 0.5 s |") {
		t.Errorf("render = %s", out)
	}
}

func TestFailuresAndBuildErrors(t *testing.T) {
	in := passing + "\n" + `{"Action":"fail","Package":"q","Test":"TestBroken","Elapsed":0.1}` + "\n" +
		`{"Action":"fail","Package":"r"}` + "\nnot json"
	out := render(summarize(strings.NewReader(in)), "1", "Go")
	if !strings.HasPrefix(out, "### ❌") || !strings.Contains(out, "- `q: TestBroken`") || !strings.Contains(out, "r (package failed") {
		t.Errorf("render = %s", out)
	}
}

func TestNoResults(t *testing.T) {
	if out := render(summarize(strings.NewReader("")), "0", "Go"); !strings.Contains(out, "❌") || !strings.Contains(out, "no results") {
		t.Errorf("empty input must fail: %s", out)
	}
}
