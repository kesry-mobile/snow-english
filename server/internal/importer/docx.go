package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

const (
	docxDocumentPath = "word/document.xml"
	// maxDocxXMLBytes bounds the decompressed document.xml size so a small
	// zip cannot expand without limit.
	maxDocxXMLBytes = 32 << 20
)

// extractDOCX extracts the paragraph text of a .docx file: it reads
// word/document.xml, starts a new paragraph on <w:p>, appends <w:t> text,
// turns <w:tab/> into a space and <w:br/>/<w:cr/> into a newline.
func extractDOCX(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", wrapBadFile(err)
	}
	var doc *zip.File
	for _, f := range zr.File {
		if f.Name == docxDocumentPath {
			doc = f
			break
		}
	}
	if doc == nil {
		return "", wrapBadFile(fmt.Errorf("missing %s", docxDocumentPath))
	}
	rc, err := doc.Open()
	if err != nil {
		return "", wrapBadFile(err)
	}
	defer rc.Close()
	text, err := extractDocumentXML(io.LimitReader(rc, maxDocxXMLBytes))
	if err != nil {
		return "", err
	}
	return text, nil
}

// extractDocumentXML walks the WordprocessingML document and collects its
// plain text.
func extractDocumentXML(r io.Reader) (string, error) {
	dec := xml.NewDecoder(r)
	var b strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", wrapBadFile(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				b.WriteString(" ")
			case "br", "cr":
				b.WriteString("\n")
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				b.WriteString("\n")
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
	return b.String(), nil
}
