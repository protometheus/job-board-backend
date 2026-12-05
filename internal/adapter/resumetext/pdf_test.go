package resumetext

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// makePDF builds a one-page PDF whose page content is the given stream,
// Flate-compressed when compress is true, with a correct xref table.
func makePDF(t *testing.T, content []byte, compress bool) []byte {
	t.Helper()
	filter := ""
	if compress {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
		w.Close()
		content, filter = z.Bytes(), " /Filter /FlateDecode"
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d%s >>\nstream\n%s\nendstream", len(content), filter, content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return buf.Bytes()
}

func TestExtractPDF(t *testing.T) {
	for _, compress := range []bool{false, true} {
		doc := makePDF(t, []byte("BT /F1 12 Tf 72 720 Td (Skills: Go, Kubernetes and AWS) Tj ET"), compress)
		ex, err := Extractor{}.Extract("CV.PDF", doc)
		if err != nil || !strings.Contains(ex.Text, "Skills: Go, Kubernetes and AWS") || ex.Facts.Format != "pdf" || ex.Facts.Pages != 1 {
			t.Errorf("compress=%v: %+v, %v", compress, ex, err)
		}
	}
}

// testdata/sample-resume.pdf is a made-up resume printed to PDF by macOS
// (embedded fonts, compressed streams), like a real upload.
func TestExtractRealPDF(t *testing.T) {
	doc, err := os.ReadFile("testdata/sample-resume.pdf")
	if err != nil {
		t.Fatal(err)
	}
	ex, err := Extractor{}.Extract("sample-resume.pdf", doc)
	if err != nil {
		t.Fatal(err)
	}
	got := ex.Text
	for _, want := range []string{"Senior Backend Engineer", "7 years building backend services.",
		"Skills: Go, Python, PostgreSQL, Kubernetes, AWS, Docker, gRPC, C++, CI/CD"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestExtractPDFRejects(t *testing.T) {
	cases := []struct {
		name string
		doc  []byte
	}{
		{"not a pdf", []byte("%PDF-1.4 this is not really a pdf")},
		{"truncated", makePDF(t, []byte("BT (Go) Tj ET"), true)[:200]},
		{"no text (scanned image)", makePDF(t, []byte("q 612 0 0 792 0 0 cm Q"), true)},
		// 8 MB of spaces compresses to a few KB but decodes past the per-page cap.
		{"inflation bomb", makePDF(t, bytes.Repeat([]byte(" "), 8<<20), true)},
	}
	for _, c := range cases {
		if _, err := (Extractor{}).Extract("cv.pdf", c.doc); !errors.Is(err, usecase.ErrUnreadableResume) {
			t.Errorf("%s: err %v, want ErrUnreadableResume", c.name, err)
		}
	}
}
