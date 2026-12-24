package importer

import (
	"bytes"
	"fmt"
	"io"

	"github.com/kesry-mobile/snow-english/server/internal/pdf"
)

// extractPDF extracts the plain text of a text-based PDF using the vendored
// pure-Go reader in internal/pdf. Image-only/scanned PDFs yield empty text.
// Malformed PDFs can make the parser panic, so the call is guarded.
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
