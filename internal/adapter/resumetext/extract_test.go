package resumetext

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

func makeDocx(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const documentXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:r><w:t>Jane Doe</w:t></w:r></w:p>
<w:p><w:r><w:t xml:space="preserve">Skills: </w:t></w:r><w:r><w:t>Go</w:t></w:r><w:r><w:tab/><w:t>AWS &amp; Kubernetes</w:t><w:br/><w:t>Python</w:t></w:r></w:p>
<w:sectPr><w:pgSz w:w="12240"/></w:sectPr>
</w:body></w:document>`

func TestExtractDocx(t *testing.T) {
	doc := makeDocx(t, map[string]string{"word/document.xml": documentXML, "[Content_Types].xml": "<Types/>"})
	got, err := Extractor{}.Extract("Resume.DOCX", doc)
	if err != nil {
		t.Fatal(err)
	}
	want := "Jane Doe\nSkills: Go\tAWS & Kubernetes\nPython\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestExtractPlainText(t *testing.T) {
	for _, name := range []string{"cv.txt", "cv.md"} {
		got, err := Extractor{}.Extract(name, []byte("\xef\xbb\xbfGo and Rust"))
		if err != nil || got != "Go and Rust" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestExtractRejects(t *testing.T) {
	cases := []struct {
		name, file string
		content    []byte
		want       error
	}{
		{"doc", "cv.doc", []byte("\xd0\xcf\x11\xe0"), usecase.ErrUnsupportedResume},
		{"no extension", "resume", []byte("Go"), usecase.ErrUnsupportedResume},
		{"binary text", "cv.txt", []byte("Go\x00\x01"), usecase.ErrUnreadableResume},
		{"invalid utf8", "cv.txt", []byte{0xff, 0xfe, 'G'}, usecase.ErrUnreadableResume},
		{"not a zip", "cv.docx", []byte("plain"), usecase.ErrUnreadableResume},
		{"no body", "cv.docx", makeDocx(t, map[string]string{"word/other.xml": "<x/>"}), usecase.ErrUnreadableResume},
		{"bad xml", "cv.docx", makeDocx(t, map[string]string{"word/document.xml": "<w:document><w:t>Go"}), usecase.ErrUnreadableResume},
	}
	for _, c := range cases {
		if _, err := (Extractor{}).Extract(c.file, c.content); !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", c.name, err, c.want)
		}
	}
}

func TestExtractCapsHugeBodies(t *testing.T) {
	body := `<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>` + strings.Repeat("Go ", 1<<20) + `</w:t></w:r></w:p></w:body></w:document>`
	got, err := Extractor{}.Extract("cv.docx", makeDocx(t, map[string]string{"word/document.xml": body}))
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(got)); n != maxTextRunes {
		t.Fatalf("got %d runes, want %d", n, maxTextRunes)
	}
}
