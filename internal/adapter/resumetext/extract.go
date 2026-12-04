// Package resumetext extracts plain text from uploaded resume files: .txt and
// .md as UTF-8, .docx with the standard library (it's a zip of XML), and .pdf
// with github.com/ledongthuc/pdf. It only translates bytes to text;
// interpreting the text is the domain's job.
package resumetext

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

const (
	maxDocumentXML = 20 << 20  // unpacked word/document.xml; stops zip bombs
	maxTextRunes   = 200 << 10 // more text than any resume needs
)

// Extractor implements usecase.TextExtractor.
type Extractor struct{}

var _ usecase.TextExtractor = Extractor{}

// Extract returns the file's plain text, chosen by its extension.
func (Extractor) Extract(filename string, content []byte) (string, error) {
	var (
		text string
		err  error
	)
	switch ext := extension(filename); ext {
	case ".txt", ".md":
		text, err = plainText(content)
	case ".docx":
		text, err = docxText(content)
	case ".pdf":
		text, err = pdfText(content)
	default:
		return "", fmt.Errorf("extension %q: %w", ext, usecase.ErrUnsupportedResume)
	}
	if err != nil {
		return "", err
	}
	return truncateRunes(text, maxTextRunes), nil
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

func docxText(b []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", fmt.Errorf("opening docx: %v: %w", err, usecase.ErrUnreadableResume)
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		if f.UncompressedSize64 > maxDocumentXML {
			return "", fmt.Errorf("docx body is %d bytes: %w", f.UncompressedSize64, usecase.ErrUnreadableResume)
		}
		rc, err := f.Open()
		if err != nil {
			return "", fmt.Errorf("opening docx body: %v: %w", err, usecase.ErrUnreadableResume)
		}
		defer rc.Close()
		// The declared size can lie, so the reader is capped too.
		return documentText(io.LimitReader(rc, maxDocumentXML))
	}
	return "", fmt.Errorf("docx has no word/document.xml: %w", usecase.ErrUnreadableResume)
}

// documentText collects the text runs (w:t) of a WordprocessingML body, with
// a line break per paragraph and for explicit breaks, and a tab for tabs.
func documentText(r io.Reader) (string, error) {
	dec := xml.NewDecoder(r)
	var sb strings.Builder
	inText := false
	for sb.Len() < maxTextRunes*utf8.UTFMax {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("parsing docx body: %v: %w", err, usecase.ErrUnreadableResume)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				sb.WriteByte('\t')
			case "br", "cr":
				sb.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				sb.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				sb.Write(t)
			}
		}
	}
	return sb.String(), nil
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
