// Package importer extracts plain text from uploaded study material
// (.txt, .md, .docx, .pdf) or pasted text. Files are processed in memory and
// never written to disk. See docs/design/knowledge-import.md §2.
package importer

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Upload limits from docs/design/knowledge-import.md §2.
const (
	// MaxFileBytes is the maximum accepted upload size (10 MiB).
	MaxFileBytes = 10 << 20
	// MaxTextChars is the maximum number of characters of extracted text.
	MaxTextChars = 200000
)

// Source types stored in knowledge_imports.source_type.
const (
	SourceText = "text"
	SourceTxt  = "txt"
	SourceMd   = "md"
	SourceDocx = "docx"
	SourcePDF  = "pdf"
)

// Errors returned by Extract and CleanText. Their messages are shown to the
// admin user as BAD_REQUEST messages.
var (
	ErrEmptyText   = errors.New("未提取到文字（可能是扫描件），请改用文字版 PDF、.docx 或直接粘贴文本")
	ErrTooLongText = errors.New("提取文本不能超过 200000 个字符")
	ErrTooLarge    = errors.New("文件不能超过 10 MiB")
	ErrUnsupported = errors.New("不支持的文件格式，仅支持 .pdf、.docx、.txt、.md")
	ErrLegacyDoc   = errors.New("不支持 .doc 格式，请另存为 .docx 后重试")
	ErrBadFile     = errors.New("文件解析失败")
)

// SourceType returns the source_type for a filename: txt, md, docx, pdf, or
// "doc" for the unsupported legacy .doc format. It returns "" for any other
// extension.
func SourceType(filename string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(filename))) {
	case ".txt":
		return SourceTxt
	case ".md", ".markdown":
		return SourceMd
	case ".docx":
		return SourceDocx
	case ".pdf":
		return SourcePDF
	case ".doc":
		return "doc"
	}
	return ""
}

// Extract extracts plain text from an uploaded file. The format is chosen from
// the filename extension. It returns the cleaned text and its source type
// (txt, md, docx or pdf). Files larger than MaxFileBytes, empty/symbol-only
// text and text longer than MaxTextChars are rejected with a descriptive
// error.
func Extract(filename string, data []byte) (text string, sourceType string, err error) {
	if len(data) > MaxFileBytes {
		return "", "", ErrTooLarge
	}
	kind := SourceType(filename)
	var raw string
	switch kind {
	case SourceTxt:
		raw = string(data)
	case SourceMd:
		raw = CleanMarkdown(string(data))
	case SourceDocx:
		raw, err = extractDOCX(data)
		if err != nil {
			return "", "", err
		}
	case SourcePDF:
		raw, err = extractPDF(data)
		if err != nil {
			return "", "", err
		}
	case "doc":
		return "", "", ErrLegacyDoc
	default:
		return "", "", ErrUnsupported
	}
	cleaned, err := CleanText(raw)
	if err != nil {
		return "", "", err
	}
	return cleaned, kind, nil
}

// CleanText normalizes extracted or pasted text: it removes a leading UTF-8
// BOM, converts CRLF/CR to LF, replaces non-breaking spaces, trims trailing
// whitespace per line, collapses runs of blank lines to a single blank line
// and trims the result. Text with no letter or digit yields ErrEmptyText and
// text longer than MaxTextChars yields ErrTooLongText.
func CleanText(text string) (string, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\u00a0", " ")

	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			if len(out) > 0 && !blank {
				out = append(out, "")
				blank = true
			}
			continue
		}
		out = append(out, line)
		blank = false
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	cleaned := strings.Join(out, "\n")
	if !hasContent(cleaned) {
		return "", ErrEmptyText
	}
	if utf8.RuneCountInString(cleaned) > MaxTextChars {
		return "", ErrTooLongText
	}
	return cleaned, nil
}

// hasContent reports whether s contains at least one letter or digit.
func hasContent(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// SplitParagraphs splits cleaned text into paragraphs separated by blank
// lines. Leading and trailing blank lines are ignored and empty paragraphs are
// dropped.
func SplitParagraphs(text string) []string {
	var (
		out []string
		cur []string
	)
	flush := func() {
		if len(cur) == 0 {
			return
		}
		p := strings.TrimSpace(strings.Join(cur, "\n"))
		cur = cur[:0]
		if p != "" {
			out = append(out, p)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		cur = append(cur, line)
	}
	flush()
	return out
}

// wrapBadFile returns an ErrBadFile-wrapped error for a parser failure.
func wrapBadFile(err error) error {
	return fmt.Errorf("%w: %v", ErrBadFile, err)
}
