//go:build integration

package integration

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"testing"
	"time"
)

// resumeLines is a made-up resume.
var resumeLines = []string{
	"Jane Doe", "jane.doe@example.com", "555-010-0100", "",
	"Summary", "Backend engineer with 7 years of experience building Go services.", "",
	"Experience", "Senior Backend Engineer, Example Corp",
	"- Built Go and PostgreSQL services on AWS, cutting latency by 40%.",
	"- Led a team of 4 engineers and ran Docker and Kubernetes in production.", "",
	"Skills", "Go, PostgreSQL, AWS, Docker, Kubernetes, Python", "",
	"Education", "B.S. Computer Science",
}

// makeDocx builds a minimal Word file holding the lines.
func makeDocx(t *testing.T, lines []string) []byte {
	t.Helper()
	var paragraphs strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&paragraphs, `<w:p><w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, html.EscapeString(l))
	}
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + paragraphs.String() + `</w:body></w:document>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(doc)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func skillNames(body map[string]any) map[string]bool {
	names := map[string]bool{}
	list, _ := body["skills"].([]any)
	for _, s := range list {
		names[s.(map[string]any)["name"].(string)] = true
	}
	return names
}

// TestResumeFlow uploads a made-up .docx, retargets it, edits its skills and deletes it.
func TestResumeFlow(t *testing.T) {
	t.Cleanup(func() { send(t, "DELETE", "/api/resume", nil) })

	up := send(t, "PUT", "/api/resume", map[string]string{"filename": "jane-doe.docx",
		"contentBase64": base64.StdEncoding.EncodeToString(makeDocx(t, resumeLines)), "targetRole": "Backend Engineer"})
	wantStatus(t, up, 200)
	body := up.json(t)
	if !skillNames(body)["Go"] || !skillNames(body)["PostgreSQL"] || body["filename"] != "jane-doe.docx" || body["target"] == nil {
		t.Fatalf("upload = %.400s", up.body)
	}
	if ats, _ := body["ats"].(map[string]any); ats == nil || ats["score"] == nil {
		t.Errorf("upload lacks an ATS score: %.300s", up.body)
	}

	wantStatus(t, get(t, "/api/resume"), 200)

	retarget := send(t, "PUT", "/api/resume/target", map[string]string{"targetRole": "Data Engineer"})
	wantStatus(t, retarget, 200)
	if target, _ := retarget.json(t)["target"].(map[string]any); target["title"] != "Data Engineer" {
		t.Errorf("target = %v", target)
	}

	edit := send(t, "PUT", "/api/resume/skills", map[string]any{"add": []string{"Rust"}, "remove": []string{"Python"}})
	wantStatus(t, edit, 200)
	if names := skillNames(edit.json(t)); !names["Rust"] || names["Python"] {
		t.Errorf("skills after edit = %v", names)
	}
	wantStatus(t, send(t, "PUT", "/api/resume/skills", map[string]any{"add": []string{"Not A Real Skill"}}), 400)

	wantStatus(t, send(t, "DELETE", "/api/resume", nil), 200)
	wantStatus(t, get(t, "/api/resume"), 404)
}

// TestResumeReview accepts the model's or the rules' review, as long as its shape is valid.
func TestResumeReview(t *testing.T) {
	text := strings.Join(resumeLines, "\n") + "\nResponsible for utilizing tools. Worked on dashboards."
	data, err := json.Marshal(map[string]string{"text": text, "targetRole": "Backend Engineer"})
	if err != nil {
		t.Fatal(err)
	}
	r := call(t, "POST", "/api/resume/review", map[string]string{"Content-Type": "application/json", "Origin": extensionOrigin}, data, 5*time.Minute)
	wantStatus(t, r, 200)
	body := r.json(t)
	score, ok := body["score"].(float64)
	if !ok || score < 0 || score > 100 {
		t.Fatalf("score = %v", body["score"])
	}
	suggestions, ok := body["suggestions"].([]any)
	if !ok {
		t.Fatalf("suggestions = %v", body["suggestions"])
	}
	for _, s := range suggestions {
		m := s.(map[string]any)
		for _, key := range []string{"id", "rule", "title", "detail", "start", "end", "original", "replacement"} {
			if _, present := m[key]; !present {
				t.Errorf("suggestion lacks %q: %v", key, m)
			}
		}
	}
}
