package analyze

import (
	"sort"
	"strings"
)

// Sentence kinds stored in knowledge_sentences.kind.
const (
	SentenceShort = "short"
	SentenceLong  = "long"
	SentenceHard  = "hard"
)

// MaxImportWords is the maximum number of distinct content words kept for one
// imported document.
const MaxImportWords = 300

// clauseGrammarCodes are the grammar hits that mark a sentence as containing a
// subordinate clause.
var clauseGrammarCodes = map[string]struct{}{
	"relative_clause":  {},
	"object_clause":    {},
	"adverbial_clause": {},
}

// SentenceWordCount counts the English word tokens of a sentence, including
// stopwords, using the same token pattern as ExtractWords.
func SentenceWordCount(text string) int {
	text = strings.ReplaceAll(text, "’", "'")
	return len(wordPattern.FindAllString(text, -1))
}

// ClassifySentence classifies an English sentence as short, long or hard
// (long and difficult) according to docs/design/knowledge-import.md §3.2:
//
//   - hard: more than 20 words, or at least 3 grammar hits, or at least 14
//     words with a relative/object/adverbial clause;
//   - long: not hard and at least 9 words;
//   - short: everything else (at most 8 words).
func ClassifySentence(text string) string {
	wordCount := SentenceWordCount(text)
	grammar := DetectGrammar(text)
	hasClause := false
	for _, hit := range grammar {
		if _, ok := clauseGrammarCodes[hit.Code]; ok {
			hasClause = true
			break
		}
	}
	if wordCount > 20 || len(grammar) >= 3 || (wordCount >= 14 && hasClause) {
		return SentenceHard
	}
	if wordCount >= 9 {
		return SentenceLong
	}
	return SentenceShort
}

// WordFrequency is one content word of an imported document together with its
// total occurrences and the sentence of its first occurrence.
type WordFrequency struct {
	Word          string
	Frequency     int
	FirstSentence string
}

// contentWordTokens returns every content-word token of text (with
// duplicates), applying the same normalization rules as ExtractWords:
// lowercase, contractions expanded, stopwords dropped, simple lemmatization,
// and words shorter than two characters dropped.
func contentWordTokens(text string) []string {
	text = strings.ReplaceAll(text, "’", "'")
	matches := wordPattern.FindAllString(text, -1)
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
		out = append(out, w)
	}
	return out
}

// WordFrequencies counts the content words of the given sentences. The result
// is ordered by frequency descending and then by first appearance, and is
// capped at MaxImportWords entries.
func WordFrequencies(sentences []string) []WordFrequency {
	counts := make(map[string]int)
	firstIndex := make(map[string]int)
	order := make([]string, 0)
	for i, sentence := range sentences {
		for _, w := range contentWordTokens(sentence) {
			if _, ok := counts[w]; !ok {
				order = append(order, w)
				firstIndex[w] = i
			}
			counts[w]++
		}
	}
	out := make([]WordFrequency, 0, len(order))
	for _, w := range order {
		out = append(out, WordFrequency{
			Word:          w,
			Frequency:     counts[w],
			FirstSentence: strings.TrimSpace(sentences[firstIndex[w]]),
		})
	}
	// order already lists words by first appearance, so a stable sort on
	// frequency keeps that order for ties.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Frequency > out[j].Frequency })
	if len(out) > MaxImportWords {
		out = out[:MaxImportWords]
	}
	return out
}
