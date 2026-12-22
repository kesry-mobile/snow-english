package analyze

import (
	"strings"
	"unicode"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// Segment is one paragraph/block of a saved sentence or article: the original
// text and its translation.
type Segment struct {
	Text        string
	Translation string
}

// Sentence is the analysis result for one sentence.
type Sentence struct {
	Text        string
	Translation string
	Grammar     []model.GrammarHit
	Words       []string
}

// abbreviations are single-word titles/abbreviations that do not end a
// sentence when followed by a period.
var abbreviations = newSet(`mr mrs ms dr prof sr jr st vs fig dept univ approx
gen col capt lt sgt rev hon jan feb mar apr jun jul aug sep sept oct nov dec`)

// dottedAbbreviations are abbreviations written with internal dots.
var dottedAbbreviations = newSet(`e.g i.e u.s u.k a.m p.m`)

// SplitSentences splits text into sentences on . ! ? 。 ！ ？, keeping the
// terminal punctuation inside each sentence. It tolerates common abbreviations
// (Mr. / Mrs. / Ms. / Dr. / etc. / e.g. / i.e.), decimal points, initials and
// closing quotes, collapses internal whitespace (including newlines, which
// are treated as ordinary whitespace), and drops empty or symbol-only
// fragments. Separate paragraphs are analysed via separate segments.
func SplitSentences(text string) []string {
	var sentences []string
	var buf strings.Builder
	runes := []rune(text)
	n := len(runes)
	flush := func() {
		s := strings.Join(strings.Fields(buf.String()), " ")
		buf.Reset()
		if s == "" || !hasContent(s) {
			return
		}
		sentences = append(sentences, s)
	}
	i := 0
	for i < n {
		r := runes[i]
		if !isTerminalRune(r) {
			buf.WriteRune(r)
			i++
			continue
		}
		// Write the whole terminal run (handles ... ?! !! 。！) and any
		// closing quotes/brackets directly after it.
		buf.WriteRune(r)
		j := i + 1
		for j < n && isTerminalRune(runes[j]) {
			buf.WriteRune(runes[j])
			j++
		}
		quoteStart := j
		for j < n && isClosingRune(runes[j]) {
			buf.WriteRune(runes[j])
			j++
		}
		if r == '.' && !isBoundaryDot(runes, i, j) {
			i = j
			continue
		}
		next := nextNonSpaceRune(runes, j)
		if quoteStart < j && next < n && (unicode.IsLower(runes[next]) || runes[next] == ',' || runes[next] == ';') {
			// Dialogue tag after a quoted sentence: "Hello!" she said.
			i = j
			continue
		}
		flush()
		i = j
	}
	flush()
	return sentences
}

func isTerminalRune(r rune) bool {
	switch r {
	case '.', '!', '?', '。', '！', '？':
		return true
	}
	return false
}

func isTranslationTerminal(r rune) bool {
	switch r {
	case '。', '！', '？', '；', '!', '?', ';', '.':
		return true
	}
	return false
}

func isClosingRune(r rune) bool {
	switch r {
	case '"', '\'', '”', '’', ')', ']', '}', '」', '』', '）', '》', '】':
		return true
	}
	return false
}

// isBoundaryDot reports whether the period at runes[dot] terminates a
// sentence. after is the index just past the terminal run and closing quotes.
func isBoundaryDot(runes []rune, dot, after int) bool {
	n := len(runes)
	// Decimal point: 3.14
	if dot > 0 && dot+1 < n && unicode.IsDigit(runes[dot-1]) && unicode.IsDigit(runes[dot+1]) {
		return false
	}
	// Dotted abbreviation in progress: e.g. / i.e. / U.S. / a.m.
	if dot+2 < n && unicode.IsLetter(runes[dot+1]) && runes[dot+2] == '.' {
		return false
	}
	// Word (possibly containing dots) directly before the period.
	start := dot
	for start > 0 && (unicode.IsLetter(runes[start-1]) || runes[start-1] == '.') {
		start--
	}
	tokenRunes := runes[start:dot]
	if len(tokenRunes) == 0 {
		return true
	}
	if len(tokenRunes) == 1 && unicode.IsUpper(tokenRunes[0]) {
		// Initial, e.g. "J. K. Rowling".
		return false
	}
	token := strings.ToLower(string(tokenRunes))
	if _, ok := dottedAbbreviations[token]; ok {
		if token == "e.g" || token == "i.e" {
			return false
		}
		// Abbreviations such as a.m. / p.m. / U.S. can end a sentence when
		// followed by a capitalized new sentence.
		next := nextNonSpaceRune(runes, after)
		return next < n && unicode.IsUpper(runes[next])
	}
	clean := strings.ReplaceAll(token, ".", "")
	if _, ok := abbreviations[clean]; ok {
		return false
	}
	switch clean {
	case "no":
		next := nextNonSpaceRune(runes, after)
		return !(next < n && unicode.IsDigit(runes[next]))
	case "etc", "inc", "ltd", "co", "corp":
		// Sentence-final when followed by a new capitalized sentence,
		// otherwise part of a list or company name.
		next := nextNonSpaceRune(runes, after)
		return next < n && unicode.IsUpper(runes[next])
	}
	return true
}

// nextNonSpaceRune returns the index of the first rune at or after i that is
// not a space or tab, or len(runes) when none exists.
func nextNonSpaceRune(runes []rune, i int) int {
	for i < len(runes) && (runes[i] == ' ' || runes[i] == '\t' || runes[i] == '\u00a0') {
		i++
	}
	return i
}

func hasContent(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// splitTranslations splits a translation on Chinese sentence-ending
// punctuation (。！？；) as well as ASCII ! ? ; and sentence-final periods.
// Terminal punctuation is kept.
func splitTranslations(text string) []string {
	var parts []string
	var buf strings.Builder
	runes := []rune(text)
	n := len(runes)
	flush := func() {
		s := strings.Join(strings.Fields(buf.String()), " ")
		buf.Reset()
		if s == "" || !hasContent(s) {
			return
		}
		parts = append(parts, s)
	}
	i := 0
	for i < n {
		r := runes[i]
		if !isTranslationTerminal(r) {
			buf.WriteRune(r)
			i++
			continue
		}
		if r == '.' {
			prevDigit := i > 0 && unicode.IsDigit(runes[i-1])
			nextDigit := i+1 < n && unicode.IsDigit(runes[i+1])
			if prevDigit && nextDigit {
				buf.WriteRune(r)
				i++
				continue
			}
			if i+1 < n && !unicode.IsSpace(runes[i+1]) && !isClosingRune(runes[i+1]) {
				buf.WriteRune(r)
				i++
				continue
			}
		}
		buf.WriteRune(r)
		j := i + 1
		for j < n && isTranslationTerminal(runes[j]) {
			buf.WriteRune(runes[j])
			j++
		}
		for j < n && isClosingRune(runes[j]) {
			buf.WriteRune(runes[j])
			j++
		}
		flush()
		i = j
	}
	flush()
	return parts
}

// AnalyzeSegments splits every segment into sentences, aligns translations,
// extracts content words and detects grammar. Grammar and Words are never nil.
func AnalyzeSegments(segments []Segment) []Sentence {
	out := []Sentence{}
	for _, seg := range segments {
		text := strings.TrimSpace(seg.Text)
		if text == "" {
			continue
		}
		texts := SplitSentences(text)
		if len(texts) == 0 {
			continue
		}
		translations := make([]string, len(texts))
		tr := strings.TrimSpace(seg.Translation)
		if tr != "" {
			if len(texts) == 1 {
				translations[0] = tr
			} else {
				parts := splitTranslations(tr)
				if len(parts) == len(texts) {
					copy(translations, parts)
				} else {
					translations[0] = tr
				}
			}
		}
		for i, t := range texts {
			out = append(out, Sentence{
				Text:        t,
				Translation: translations[i],
				Grammar:     DetectGrammar(t),
				Words:       ExtractWords(t),
			})
		}
	}
	return out
}
