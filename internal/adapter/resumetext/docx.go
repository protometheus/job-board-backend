package resumetext

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/protometheus/claude-poc-backend/internal/domain"
	"github.com/protometheus/claude-poc-backend/internal/usecase"
)

// Header and footer caps: each unpacked part, how many parts are read, and
// their combined text. A normal document has at most six (three per section).
const (
	maxHeaderFooterXML   = 1 << 20
	maxHeaderFooterParts = 6
	maxHeaderFooterText  = 16 << 10
)

var headerFooterPart = regexp.MustCompile(`^word/(?:header|footer)\d*\.xml$`)

// docxLayout counts the WordprocessingML structures ATS parsers trip over.
type docxLayout struct {
	tables, textBoxes int
	multiColumn       bool
}

// docxText reads the body text of a .docx, its layout facts, and the text of
// its headers and footers (where an ATS often doesn't look).
func docxText(b []byte) (string, domain.DocFacts, error) {
	facts := domain.DocFacts{Format: "docx"}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", facts, fmt.Errorf("opening docx: %v: %w", err, usecase.ErrUnreadableResume)
	}
	var body *zip.File
	var hf strings.Builder
	parts := 0
	for _, f := range zr.File {
		switch {
		case f.Name == "word/document.xml":
			body = f
		case headerFooterPart.MatchString(f.Name) && parts < maxHeaderFooterParts && hf.Len() < maxHeaderFooterText:
			parts++
			// Best effort: an unreadable header just isn't reported.
			if text, _, err := readPart(f, maxHeaderFooterXML); err == nil {
				hf.WriteString(text)
			}
		}
	}
	if body == nil {
		return "", facts, fmt.Errorf("docx has no word/document.xml: %w", usecase.ErrUnreadableResume)
	}
	text, layout, err := readPart(body, maxDocumentXML)
	if err != nil {
		return "", facts, err
	}
	facts.Tables, facts.TextBoxes, facts.MultiColumn = layout.tables, layout.textBoxes, layout.multiColumn
	facts.HeaderFooterText = truncateRunes(hf.String(), maxHeaderFooterText)
	return text, facts, nil
}

// readPart opens one XML part of the zip, capping its unpacked size.
func readPart(f *zip.File, limit int64) (string, docxLayout, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return "", docxLayout{}, fmt.Errorf("docx part %s is %d bytes: %w", f.Name, f.UncompressedSize64, usecase.ErrUnreadableResume)
	}
	rc, err := f.Open()
	if err != nil {
		return "", docxLayout{}, fmt.Errorf("opening docx part %s: %v: %w", f.Name, err, usecase.ErrUnreadableResume)
	}
	defer rc.Close()
	// The declared size can lie, so the reader is capped too.
	return documentText(io.LimitReader(rc, limit))
}

// documentText collects the text runs (w:t) of a WordprocessingML part, with
// a line break per paragraph and for explicit breaks, and a tab for tabs. It
// also counts tables, text boxes and multi-column sections.
func documentText(r io.Reader) (string, docxLayout, error) {
	dec := xml.NewDecoder(r)
	var sb strings.Builder
	var layout docxLayout
	inText := false
	for sb.Len() < maxTextRunes*utf8.UTFMax {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", layout, fmt.Errorf("parsing docx body: %v: %w", err, usecase.ErrUnreadableResume)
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
			case "tbl":
				layout.tables++
			case "txbxContent":
				layout.textBoxes++
			case "cols":
				for _, a := range t.Attr {
					if a.Name.Local == "num" && a.Value != "" && a.Value != "1" {
						layout.multiColumn = true
					}
				}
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
	return sb.String(), layout, nil
}
