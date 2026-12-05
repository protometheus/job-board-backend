// Package resumetext extracts plain text from uploaded resume files: .txt and
// .md as UTF-8, .docx with the standard library (it's a zip of XML), and .pdf
// with github.com/ledongthuc/pdf. It only translates bytes to text;
// interpreting the text is the domain's job.
package resumetext

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

const (
	maxDocumentXML = 20 << 20  // unpacked word/document.xml; stops zip bombs
	maxTextRunes   = 200 << 10 // more text than any resume needs
)

// Extractor implements usecase.TextExtractor.
type Extractor struct{}

var _ usecase.TextExtractor = Extractor{}

// Extract returns the file's plain text and layout facts, chosen by its extension.
func (Extractor) Extract(filename string, content []byte) (usecase.Extraction, error) {
	var (
		text  string
		facts domain.DocFacts
		err   error
	)
	switch ext := extension(filename); ext {
	case ".txt", ".md":
		text, err = plainText(content)
		facts.Format = ext[1:]
		if ext == ".md" {
			facts.MarkdownMarks = markdownMarks(text)
		}
	case ".docx":
		text, facts, err = docxText(content)
	case ".pdf":
		text, facts.Pages, err = pdfText(content)
		facts.Format = "pdf"
	default:
		return usecase.Extraction{}, fmt.Errorf("extension %q: %w", ext, usecase.ErrUnsupportedResume)
	}
	if err != nil {
		return usecase.Extraction{}, err
	}
	return usecase.Extraction{Text: truncateRunes(text, maxTextRunes), Facts: facts}, nil
}

func extension(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return strings.ToLower(name[i:])
	}
	return ""
}

func plainText(b []byte) (string, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) // UTF-8 BOM
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", fmt.Errorf("text file is not UTF-8: %w", usecase.ErrUnreadableResume)
	}
	return string(b), nil
}

// markdownMarks counts lines carrying Markdown syntax an ATS reads literally:
// headings, bold or italics markers and inline links.
func markdownMarks(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") || strings.Contains(t, "**") || strings.Contains(t, "__") || strings.Contains(t, "](") {
			n++
		}
	}
	return n
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
