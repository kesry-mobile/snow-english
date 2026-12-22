package analyze

import (
	"regexp"
	"strings"
)

var wordPattern = regexp.MustCompile(`[A-Za-z]+(?:'[A-Za-z]+)?`)

// normalizeToken lowercases a raw regex match, expands known contractions and
// strips possessive/contraction tails.
func normalizeToken(raw string) string {
	s := strings.ToLower(strings.ReplaceAll(raw, "’", "'"))
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if mapped, ok := contractions[s]; ok {
		return mapped
	}
	if i := strings.IndexByte(s, '\''); i >= 0 {
		return s[:i]
	}
	return s
}

func isStopword(w string) bool {
	_, ok := stopwords[w]
	return ok
}

// NormalizeWord converts a single user-supplied word (for example the `word`
// query parameter of GET /examples) into the normalized lemma stored in
// sentence_words. It returns "" when the input contains no word.
func NormalizeWord(raw string) string {
	s := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "’", "'"))
	if s == "" {
		return ""
	}
	m := wordPattern.FindString(s)
	if m == "" {
		return ""
	}
	s = normalizeToken(m)
	if s == "" {
		return ""
	}
	return Lemmatize(s)
}

// ExtractWords returns the unique content words of text in order of first
// appearance, lowercased, without stopwords, lemmatized and at least two
// characters long.
func ExtractWords(text string) []string {
	text = strings.ReplaceAll(text, "’", "'")
	matches := wordPattern.FindAllString(text, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		w := normalizeToken(m)
		if w == "" || isStopword(w) {
			continue
		}
		w = Lemmatize(w)
		if w == "" || len(w) < 2 || isStopword(w) {
			continue
		}
		if _, ok := seen[w]; ok {
			continue
		}
		seen[w] = struct{}{}
		out = append(out, w)
	}
	return out
}

// Lemmatize applies the irregular table and simple suffix rules from
// docs/design/passage-analysis.md §4.2 to a lowercase English word.
func Lemmatize(word string) string {
	w := strings.ToLower(strings.TrimSpace(word))
	if w == "" {
		return w
	}
	if lemma, ok := irregulars[w]; ok {
		return lemma
	}
	if _, ok := keepSWords[w]; ok {
		return w
	}
	if _, ok := commonVerbs[w]; ok {
		return w
	}
	if len(w) <= 3 {
		return w
	}
	if strings.HasSuffix(w, "ies") && len(w) > 4 {
		return w[:len(w)-3] + "y"
	}
	if strings.HasSuffix(w, "ied") && len(w) > 4 {
		return w[:len(w)-3] + "y"
	}
	if strings.HasSuffix(w, "ing") && len(w) > 4 {
		if lemma, ok := lemmaFromIng(w); ok {
			return lemma
		}
		return w
	}
	if strings.HasSuffix(w, "ed") && len(w) > 3 {
		if lemma, ok := lemmaFromEd(w); ok {
			return lemma
		}
		return w
	}
	if strings.HasSuffix(w, "es") && len(w) > 4 {
		switch {
		case strings.HasSuffix(w, "sses"), strings.HasSuffix(w, "xes"),
			strings.HasSuffix(w, "ches"), strings.HasSuffix(w, "shes"):
			return w[:len(w)-2]
		case strings.HasSuffix(w, "zes"):
			stem := w[:len(w)-2]
			if _, ok := commonWords[stem+"e"]; ok {
				return stem + "e"
			}
			return stem
		case strings.HasSuffix(w, "ses"):
			// phrase -> phrases, house -> houses, use -> uses
			return w[:len(w)-1]
		case strings.HasSuffix(w, "oes"):
			return w[:len(w)-2]
		}
	}
	if strings.HasSuffix(w, "s") && len(w) > 3 {
		if strings.HasSuffix(w, "ss") || strings.HasSuffix(w, "us") || strings.HasSuffix(w, "is") || strings.HasSuffix(w, "ous") {
			return w
		}
		return w[:len(w)-1]
	}
	return w
}

func lemmaFromIng(w string) (string, bool) {
	stem := w[:len(w)-3]
	if len(stem) < 2 {
		return "", false
	}
	if _, ok := keepIngWords[w]; ok {
		return w, true
	}
	if !hasVowel(stem) {
		return "", false
	}
	if _, ok := commonWords[stem]; ok {
		return stem, true
	}
	if len(stem) > 2 && isDoubleConsonantEnding(stem) {
		stem = stem[:len(stem)-1]
	}
	if _, ok := commonWords[stem]; ok {
		return stem, true
	}
	if _, ok := commonWords[stem+"e"]; ok {
		return stem + "e", true
	}
	return stem, true
}

func lemmaFromEd(w string) (string, bool) {
	stem := w[:len(w)-2]
	if len(stem) < 2 {
		return "", false
	}
	if _, ok := keepEdWords[w]; ok {
		return w, true
	}
	if _, ok := commonWords[stem]; ok {
		return stem, true
	}
	if len(stem) > 2 && isDoubleConsonantEnding(stem) {
		stem = stem[:len(stem)-1]
	}
	if _, ok := commonWords[stem]; ok {
		return stem, true
	}
	if _, ok := commonWords[stem+"e"]; ok {
		return stem + "e", true
	}
	return stem, true
}

func hasVowel(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 'a', 'e', 'i', 'o', 'u', 'y':
			return true
		}
	}
	return false
}

func isDoubleConsonantEnding(s string) bool {
	if len(s) < 2 {
		return false
	}
	a, b := s[len(s)-2], s[len(s)-1]
	if a != b {
		return false
	}
	return !hasVowel(string([]byte{a}))
}
