package importer

import (
	"regexp"
	"strings"
)

var (
	mdCodeFenceRe    = regexp.MustCompile("^\\s*(```|~~~)")
	mdHeadingRe      = regexp.MustCompile(`^\s{0,3}#{1,6}\s+`)
	mdBlockquoteRe   = regexp.MustCompile(`^\s{0,3}>\s?`)
	mdUnorderedRe    = regexp.MustCompile(`^\s{0,3}[-*+]\s+`)
	mdOrderedRe      = regexp.MustCompile(`^\s{0,3}\d{1,9}[.)]\s+`)
	mdRuleRe         = regexp.MustCompile(`^\s{0,3}([-*_])(?:\s*[-*_]){2,}\s*$`)
	mdSetextRe       = regexp.MustCompile(`^\s{0,3}(=+|-+)\s*$`)
	mdImageRe        = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	mdLinkRe         = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdInlineCodeRe   = regexp.MustCompile("`([^`]*)`")
	mdBoldRe         = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdBoldUnderRe    = regexp.MustCompile(`__([^_]+)__`)
	mdStrikeRe       = regexp.MustCompile(`~~([^~]+)~~`)
	mdItalicStarRe   = regexp.MustCompile(`\*([^*\n]+)\*`)
	mdItalicUnderRe  = regexp.MustCompile(`(^|[^A-Za-z0-9_])_([^_\n]+)_([^A-Za-z0-9_]|$)`)
)

// CleanMarkdown removes common Markdown markup while keeping the visible text:
// heading markers, list markers, blockquotes, code fences, horizontal rules,
// emphasis and inline-code markers, and link/image syntax (the link text is
// kept). The result is plain text suitable for CleanText.
func CleanMarkdown(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	inFence := false
	for _, raw := range lines {
		if mdCodeFenceRe.MatchString(raw) {
			// Toggle a fenced code block; the fence markers themselves are
			// dropped but the code lines are kept as plain text.
			inFence = !inFence
			continue
		}
		if inFence {
			out = append(out, raw)
			continue
		}
		if mdRuleRe.MatchString(raw) || mdSetextRe.MatchString(raw) {
			continue
		}
		line := raw
		line = mdHeadingRe.ReplaceAllString(line, "")
		line = mdBlockquoteRe.ReplaceAllString(line, "")
		line = mdUnorderedRe.ReplaceAllString(line, "")
		line = mdOrderedRe.ReplaceAllString(line, "")
		line = mdImageRe.ReplaceAllString(line, "$1")
		line = mdLinkRe.ReplaceAllString(line, "$1")
		line = mdInlineCodeRe.ReplaceAllString(line, "$1")
		line = mdBoldRe.ReplaceAllString(line, "$1")
		line = mdBoldUnderRe.ReplaceAllString(line, "$1")
		line = mdStrikeRe.ReplaceAllString(line, "$1")
		line = mdItalicStarRe.ReplaceAllString(line, "$1")
		line = mdItalicUnderRe.ReplaceAllString(line, "$1$2$3")
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
