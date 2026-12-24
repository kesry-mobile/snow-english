package importer

import (
	"bytes"
	"fmt"
	"io"

	"github.com/kesry-mobile/snow-english/server/internal/pdf"
)

// MaxPDFPages is the maximum number of pages accepted in an uploaded PDF.
// Extracting text walks the page tree once per page, so a document with a
// huge page count could consume unbounded CPU and memory; such documents are
// rejected before any text is extracted.
const MaxPDFPages = 2000

// checkPDFPageLimit reports an ErrBadFile-wrapped error when a PDF has more
// pages than MaxPDFPages.
func checkPDFPageLimit(pages int) error {
	if pages > MaxPDFPages {
		return wrapBadFile(fmt.Errorf("PDF 页数超过上限 %d 页", MaxPDFPages))
	}
	return nil
}

// extractPDF extracts the plain text of a text-based PDF using the vendored
// pure-Go reader in internal/pdf. Image-only/scanned PDFs yield empty text.
// Documents with more than MaxPDFPages pages are rejected first. Malformed
// PDFs can make the parser panic, so the call is guarded.
func extractPDF(data []byte) (text string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			text = ""
			err = wrapBadFile(fmt.Errorf("panic: %v", rec))
		}
	}()
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", wrapBadFile(err)
	}
	// NumPage only reads the page tree's /Count; it does not walk the pages.
	if err := checkPDFPageLimit(reader.NumPage()); err != nil {
		return "", err
	}
	plain, err := reader.GetPlainText()
	if err != nil {
		return "", wrapBadFile(err)
	}
	b, err := io.ReadAll(io.LimitReader(plain, int64(MaxFileBytes)))
	if err != nil {
		return "", wrapBadFile(err)
	}
	return string(b), nil
}
