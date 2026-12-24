package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestExtractTxtStripsBOMAndNormalizes(t *testing.T) {
	data := []byte("\ufeffThe cat sat on the mat.\r\n\r\n\r\nThe dog ran fast.  \r\n")
	text, kind, err := Extract("Lesson.TXT", data)
	if err != nil {
		t.Fatalf("Extract(txt): %v", err)
	}
	if kind != SourceTxt {
		t.Fatalf("source type = %q, want %q", kind, SourceTxt)
	}
	want := "The cat sat on the mat.\n\nThe dog ran fast."
	if text != want {
		t.Fatalf("text = %q, want %q", text, want)
	}
}

func TestExtractMarkdown(t *testing.T) {
	data := []byte("# Title\n\n" +
		"- First item with **bold** and `code`\n" +
		"* Second item, see [the guide](https://example.com/guide)\n" +
		"1. Ordered item\n\n" +
		"```go\nfmt.Println(\"kept\")\n```\n\n" +
		"![Alt text](image.png)\n" +
		"---\n" +
		"> quoted line\n")
	text, kind, err := Extract("notes.md", data)
	if err != nil {
		t.Fatalf("Extract(md): %v", err)
	}
	if kind != SourceMd {
		t.Fatalf("source type = %q, want %q", kind, SourceMd)
	}
	for _, want := range []string{
		"Title",
		"First item with bold and code",
		"Second item, see the guide",
		"Ordered item",
		"kept",
		"Alt text",
		"quoted line",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("markdown text missing %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"#", "**", "`", "](https", "```", "---", "> "} {
		if strings.Contains(text, unwanted) {
			t.Errorf("markdown text still contains %q:\n%s", unwanted, text)
		}
	}
}

func TestExtractDocxParagraphs(t *testing.T) {
	data := buildDOCX(t, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body>
<w:p><w:r><w:t>First paragraph.</w:t></w:r></w:p>
<w:p><w:r><w:t>Second</w:t><w:tab/><w:t>paragraph.</w:t></w:r></w:p>
<w:p><w:r><w:t>Line one</w:t><w:br/><w:t>line two</w:t></w:r></w:p>
</w:body>
</w:document>`)
	text, kind, err := Extract("lesson.docx", data)
	if err != nil {
		t.Fatalf("Extract(docx): %v", err)
	}
	if kind != SourceDocx {
		t.Fatalf("source type = %q, want %q", kind, SourceDocx)
	}
	want := "First paragraph.\nSecond paragraph.\nLine one\nline two"
	if text != want {
		t.Fatalf("text = %q, want %q", text, want)
	}
}

func TestExtractDOCXRejectsInvalidArchive(t *testing.T) {
	if _, _, err := Extract("broken.docx", []byte("not a zip")); !errors.Is(err, ErrBadFile) {
		t.Fatalf("Extract(broken docx) error = %v, want ErrBadFile", err)
	}
}

func TestExtractLegacyDocUnsupported(t *testing.T) {
	_, _, err := Extract("old.doc", []byte("whatever"))
	if !errors.Is(err, ErrLegacyDoc) {
		t.Fatalf("Extract(.doc) error = %v, want ErrLegacyDoc", err)
	}
	if !strings.Contains(err.Error(), "请另存为 .docx") {
		t.Fatalf("error message = %q, want it to mention .docx", err.Error())
	}
}

func TestExtractUnsupportedExtension(t *testing.T) {
	if _, _, err := Extract("image.png", []byte("x")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Extract(.png) error = %v, want ErrUnsupported", err)
	}
}

func TestExtractEmptyOrSymbolOnlyText(t *testing.T) {
	if _, _, err := Extract("empty.txt", []byte("   \n\n")); !errors.Is(err, ErrEmptyText) {
		t.Fatalf("Extract(empty) error = %v, want ErrEmptyText", err)
	}
	if _, _, err := Extract("symbols.txt", []byte("!!! ??? --- ...")); !errors.Is(err, ErrEmptyText) {
		t.Fatalf("Extract(symbols) error = %v, want ErrEmptyText", err)
	}
	if _, err := CleanText("\ufeff\n \n"); !errors.Is(err, ErrEmptyText) {
		t.Fatalf("CleanText(empty) error = %v, want ErrEmptyText", err)
	}
}

func TestExtractRejectsTooLongText(t *testing.T) {
	data := []byte(strings.Repeat("a", MaxTextChars+1))
	if _, _, err := Extract("long.txt", data); !errors.Is(err, ErrTooLongText) {
		t.Fatalf("Extract(long) error = %v, want ErrTooLongText", err)
	}
}

func TestExtractRejectsTooLargeFile(t *testing.T) {
	data := bytes.Repeat([]byte("a"), MaxFileBytes+1)
	if _, _, err := Extract("big.txt", data); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Extract(big) error = %v, want ErrTooLarge", err)
	}
}

func TestExtractPDF(t *testing.T) {
	data := buildPDF("Hello from the PDF file.")
	text, kind, err := Extract("sample.pdf", data)
	if err != nil {
		t.Fatalf("Extract(pdf): %v", err)
	}
	if kind != SourcePDF {
		t.Fatalf("source type = %q, want %q", kind, SourcePDF)
	}
	if !strings.Contains(text, "Hello from the PDF file.") {
		t.Fatalf("pdf text = %q, want it to contain the sentence", text)
	}
}

func TestExtractPDFInvalid(t *testing.T) {
	if _, _, err := Extract("bad.pdf", []byte("not a pdf")); err == nil {
		t.Fatalf("Extract(invalid pdf) succeeded, want error")
	}
}

func TestCheckPDFPageLimit(t *testing.T) {
	for _, pages := range []int{0, 1, 1000, MaxPDFPages} {
		if err := checkPDFPageLimit(pages); err != nil {
			t.Errorf("checkPDFPageLimit(%d) = %v, want nil", pages, err)
		}
	}
	for _, pages := range []int{MaxPDFPages + 1, 100000} {
		err := checkPDFPageLimit(pages)
		if !errors.Is(err, ErrBadFile) {
			t.Errorf("checkPDFPageLimit(%d) = %v, want ErrBadFile", pages, err)
		}
	}
}

func TestExtractPDFRejectsTooManyPages(t *testing.T) {
	// The page tree advertises MaxPDFPages+1 pages, so the document is
	// rejected before any text is extracted.
	data := buildPDFWithPageCount("Hello from the PDF file.", MaxPDFPages+1)
	_, _, err := Extract("huge.pdf", data)
	if !errors.Is(err, ErrBadFile) {
		t.Fatalf("Extract(%d-page pdf) error = %v, want ErrBadFile", MaxPDFPages+1, err)
	}
	if !strings.Contains(err.Error(), "2000") {
		t.Fatalf("error %q should mention the page limit", err)
	}
}

func TestSplitParagraphs(t *testing.T) {
	paragraphs := SplitParagraphs("First line\nstill first.\n\n\nSecond paragraph.\n")
	if len(paragraphs) != 2 {
		t.Fatalf("SplitParagraphs returned %d paragraphs, want 2: %#v", len(paragraphs), paragraphs)
	}
	if paragraphs[0] != "First line\nstill first." || paragraphs[1] != "Second paragraph." {
		t.Fatalf("unexpected paragraphs: %#v", paragraphs)
	}
}

func TestSourceType(t *testing.T) {
	cases := map[string]string{
		"a.txt":      SourceTxt,
		"A.TXT":      SourceTxt,
		"b.md":       SourceMd,
		"c.markdown": SourceMd,
		"d.docx":     SourceDocx,
		"e.pdf":      SourcePDF,
		"f.doc":      "doc",
		"g.png":      "",
		"noext":      "",
	}
	for name, want := range cases {
		if got := SourceType(name); got != want {
			t.Errorf("SourceType(%q) = %q, want %q", name, got, want)
		}
	}
}

// buildDOCX builds a minimal .docx archive containing the given
// word/document.xml content.
func buildDOCX(t *testing.T, documentXML string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(docxDocumentPath)
	if err != nil {
		t.Fatalf("create docx entry: %v", err)
	}
	if _, err := w.Write([]byte(documentXML)); err != nil {
		t.Fatalf("write docx entry: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close docx archive: %v", err)
	}
	return buf.Bytes()
}

// buildPDF builds a minimal single-page text PDF with a correct cross-reference
// table so the vendored parser can read it.
func buildPDF(text string) []byte {
	return buildPDFWithPageCount(text, 1)
}

// buildPDFWithPageCount is buildPDF whose page tree advertises count pages
// while still containing a single page object. The page limit is checked from
// the advertised count, so tests can exercise it without a huge fixture.
func buildPDFWithPageCount(text string, count int) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 6)
	writeObj := func(num int, body string) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [3 0 R] /Count %d >>", count))
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	stream := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (%s) Tj ET", text)
	writeObj(5, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))

	xref := buf.Len()
	buf.WriteString("xref\n0 6\n")
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	buf.WriteString("trailer\n<< /Size 6 /Root 1 0 R >>\n")
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", xref)
	return buf.Bytes()
}
