package resumetext

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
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
	ex, err := Extractor{}.Extract("Resume.DOCX", doc)
	if err != nil {
		t.Fatal(err)
	}
	got := ex.Text
	want := "Jane Doe\nSkills: Go\tAWS & Kubernetes\nPython\n"
	if ex.Facts.Format != "docx" || ex.Facts.Tables != 0 || ex.Facts.MultiColumn {
		t.Fatalf("facts = %+v", ex.Facts)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestExtractPlainText(t *testing.T) {
	for _, name := range []string{"cv.txt", "cv.md"} {
		ex, err := Extractor{}.Extract(name, []byte("\xef\xbb\xbfGo and Rust"))
		if err != nil || ex.Text != "Go and Rust" || ex.Facts.Format != name[3:] {
			t.Errorf("%s: %+v, %v", name, ex, err)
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
	ex, err := Extractor{}.Extract("cv.docx", makeDocx(t, map[string]string{"word/document.xml": body}))
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(ex.Text)); n != maxTextRunes {
		t.Fatalf("got %d runes, want %d", n, maxTextRunes)
	}
}

func TestExtractDocxLayoutFacts(t *testing.T) {
	body := `<w:document xmlns:w="x"><w:body>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Go</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
<w:p><w:r><w:pict><w:txbxContent><w:p><w:r><w:t>Python</w:t></w:r></w:p></w:txbxContent></w:pict></w:r></w:p>
<w:sectPr><w:cols w:num="2"/></w:sectPr></w:body></w:document>`
	header := `<w:hdr xmlns:w="x"><w:p><w:r><w:t>sam@example.com</w:t></w:r></w:p></w:hdr>`
	ex, err := Extractor{}.Extract("cv.docx", makeDocx(t, map[string]string{
		"word/document.xml": body, "word/header1.xml": header, "word/footer2.xml": `<w:ftr xmlns:w="x"/>`}))
	if err != nil {
		t.Fatal(err)
	}
	f := ex.Facts
	if f.Tables != 1 || f.TextBoxes != 1 || !f.MultiColumn || !strings.Contains(f.HeaderFooterText, "sam@example.com") {
		t.Fatalf("facts = %+v", f)
	}
	if strings.Contains(ex.Text, "sam@example.com") {
		t.Fatal("header text must not be part of the body text")
	}
}

func TestExtractMarkdownMarks(t *testing.T) {
	ex, err := Extractor{}.Extract("cv.md", []byte("# Sam\n**Go** engineer\n- plain bullet\n[site](https://x.dev)"))
	if err != nil || ex.Facts.MarkdownMarks != 3 {
		t.Fatalf("%+v, %v", ex.Facts, err)
	}
}

func TestExtractDocxCapsHeaderFooterParts(t *testing.T) {
	parts := map[string]string{"word/document.xml": `<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>Go</w:t></w:r></w:p></w:body></w:document>`}
	for i := 1; i <= 50; i++ {
		parts[fmt.Sprintf("word/header%d.xml", i)] = `<w:hdr xmlns:w="x"><w:p><w:r><w:t>HDR</w:t></w:r></w:p></w:hdr>`
	}
	ex, err := Extractor{}.Extract("cv.docx", makeDocx(t, parts))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(ex.Facts.HeaderFooterText, "HDR"); n != maxHeaderFooterParts {
		t.Fatalf("read %d header parts, want %d", n, maxHeaderFooterParts)
	}
}
