package resumetext

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/ledongthuc/pdf"

	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// PDF limits. A resume is a few pages; these bound the work an odd or hostile
// file can cause. Compressed page content is measured through a capped reader
// before text is extracted, so a small file can't inflate into gigabytes.
const (
	maxPDFPages        = 30
	maxPageContentSize = 4 << 20 // decoded content stream bytes per page
)

// pdfText extracts the text of the first maxPDFPages pages, one line break
// between pages. Encrypted, damaged or image-only PDFs are unreadable.
func pdfText(b []byte) (text string, pages int, err error) {
	defer func() {
		if p := recover(); p != nil {
			text, pages, err = "", 0, fmt.Errorf("parsing pdf: %v: %w", p, usecase.ErrUnreadableResume)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", 0, fmt.Errorf("opening pdf: %v: %w", err, usecase.ErrUnreadableResume)
	}
	var sb strings.Builder
	pages = r.NumPage()
	for i := 1; i <= min(pages, maxPDFPages) && sb.Len() < maxTextRunes; i++ {
		page := r.Page(i)
		if page.V.IsNull() {
			continue
		}
		if err := checkContentSize(page.V.Key("Contents")); err != nil {
			return "", 0, fmt.Errorf("pdf page %d: %w", i, err)
		}
		pageText, err := page.GetPlainText(nil)
		if err != nil {
			return "", 0, fmt.Errorf("pdf page %d text: %v: %w", i, err, usecase.ErrUnreadableResume)
		}
		sb.WriteString(pageText)
		sb.WriteByte('\n')
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", 0, fmt.Errorf("pdf has no text (scanned image?): %w", usecase.ErrUnreadableResume)
	}
	return sb.String(), pages, nil
}

// checkContentSize decodes a page's content stream (or array of streams)
// through a capped reader, rejecting it past maxPageContentSize.
func checkContentSize(v pdf.Value) error {
	var streams []pdf.Value
	switch v.Kind() {
	case pdf.Stream:
		streams = []pdf.Value{v}
	case pdf.Array:
		for i := 0; i < v.Len(); i++ {
			streams = append(streams, v.Index(i))
		}
	}
	var total int64
	for _, s := range streams {
		if s.Kind() != pdf.Stream {
			continue
		}
		rc := s.Reader()
		n, err := io.Copy(io.Discard, io.LimitReader(rc, maxPageContentSize-total+1))
		rc.Close()
		if err != nil {
			return fmt.Errorf("decoding content: %v: %w", err, usecase.ErrUnreadableResume)
		}
		if total += n; total > maxPageContentSize {
			return fmt.Errorf("page content over %d bytes: %w", maxPageContentSize, usecase.ErrUnreadableResume)
		}
	}
	return nil
}
