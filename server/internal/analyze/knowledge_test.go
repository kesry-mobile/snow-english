package analyze

import (
	"fmt"
	"strings"
	"testing"
)

func TestSentenceWordCount(t *testing.T) {
	cases := map[string]int{
		"The cat sat on the mat.":     6,
		"Don't stop believing.":       3,
		"Hello!":                      1,
		"123 456 ...":                 0,
		"Students often read books.":  4,
		"word word .":                 2,
	}
	for text, want := range cases {
		if got := SentenceWordCount(text); got != want {
			t.Errorf("SentenceWordCount(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestClassifySentenceShort(t *testing.T) {
	if got := ClassifySentence("The cat sat on the mat."); got != SentenceShort {
		t.Fatalf("ClassifySentence(short) = %q, want %q", got, SentenceShort)
	}
	// Exactly 8 words is still short.
	sentence := "Apples bananas oranges grapes lemons melons peaches pears."
	if got := SentenceWordCount(sentence); got != 8 {
		t.Fatalf("word count = %d, want 8", got)
	}
	if got := ClassifySentence(sentence); got != SentenceShort {
		t.Fatalf("ClassifySentence(8 words) = %q, want %q", got, SentenceShort)
	}
}

func TestClassifySentenceLong(t *testing.T) {
	// 10 words, no grammar hits: long.
	sentence := "Students often read books in the school library every day."
	if got := SentenceWordCount(sentence); got != 10 {
		t.Fatalf("word count = %d, want 10", got)
	}
	if hits := DetectGrammar(sentence); len(hits) >= 3 {
		t.Fatalf("test sentence unexpectedly has %d grammar hits", len(hits))
	}
	if got := ClassifySentence(sentence); got != SentenceLong {
		t.Fatalf("ClassifySentence(10 words) = %q, want %q", got, SentenceLong)
	}
	// Exactly 9 words is long.
	nine := "Students read books in the school library every day."
	if got := SentenceWordCount(nine); got != 9 {
		t.Fatalf("word count = %d, want 9", got)
	}
	if got := ClassifySentence(nine); got != SentenceLong {
		t.Fatalf("ClassifySentence(9 words) = %q, want %q", got, SentenceLong)
	}
}

func TestClassifySentenceHardByWordCount(t *testing.T) {
	words := []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
		"eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen",
		"nineteen", "twenty", "twentyone"}
	sentence := strings.Join(words, " ") + "."
	if got := SentenceWordCount(sentence); got != 21 {
		t.Fatalf("word count = %d, want 21", got)
	}
	if got := ClassifySentence(sentence); got != SentenceHard {
		t.Fatalf("ClassifySentence(21 words) = %q, want %q", got, SentenceHard)
	}
}

func TestClassifySentenceHardByClause(t *testing.T) {
	// 17 words with a relative clause ("which") and fewer than three grammar
	// hits.
	sentence := "The book which I read in the library is very interesting for every student in our school."
	wordCount := SentenceWordCount(sentence)
	if wordCount < 14 || wordCount > 20 {
		t.Fatalf("word count = %d, want between 14 and 20", wordCount)
	}
	hits := DetectGrammar(sentence)
	if len(hits) >= 3 {
		t.Fatalf("test sentence unexpectedly has %d grammar hits", len(hits))
	}
	hasClause := false
	for _, hit := range hits {
		if hit.Code == "relative_clause" || hit.Code == "object_clause" || hit.Code == "adverbial_clause" {
			hasClause = true
		}
	}
	if !hasClause {
		t.Fatalf("test sentence did not trigger a clause grammar hit: %+v", hits)
	}
	if got := ClassifySentence(sentence); got != SentenceHard {
		t.Fatalf("ClassifySentence(clause) = %q, want %q", got, SentenceHard)
	}
}

func TestClassifySentenceHardByGrammarCount(t *testing.T) {
	// Three grammar hits with fewer than 14 words must still be hard.
	sentence := "She has finished the work that was done."
	wordCount := SentenceWordCount(sentence)
	if wordCount >= 14 {
		t.Fatalf("word count = %d, want < 14", wordCount)
	}
	if hits := DetectGrammar(sentence); len(hits) < 3 {
		t.Fatalf("grammar hits = %d, want >= 3 (%+v)", len(hits), hits)
	}
	if got := ClassifySentence(sentence); got != SentenceHard {
		t.Fatalf("ClassifySentence(grammar) = %q, want %q", got, SentenceHard)
	}
}

func TestWordFrequenciesOrdering(t *testing.T) {
	sentences := []string{
		"Cats chase mice.",
		"Dogs chase cats.",
		"Mice chase dogs quickly.",
	}
	got := WordFrequencies(sentences)
	want := []WordFrequency{
		{Word: "chase", Frequency: 3, FirstSentence: "Cats chase mice."},
		{Word: "cat", Frequency: 2, FirstSentence: "Cats chase mice."},
		{Word: "mouse", Frequency: 2, FirstSentence: "Cats chase mice."},
		{Word: "dog", Frequency: 2, FirstSentence: "Dogs chase cats."},
		{Word: "quickly", Frequency: 1, FirstSentence: "Mice chase dogs quickly."},
	}
	if len(got) != len(want) {
		t.Fatalf("WordFrequencies returned %d words, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("WordFrequencies[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestWordFrequenciesSkipsStopwordsAndCaps(t *testing.T) {
	if got := WordFrequencies([]string{"The and of to."}); len(got) != 0 {
		t.Fatalf("stopword-only sentences returned %+v, want none", got)
	}
	sentences := make([]string, 0, 320)
	for i := 0; i < 320; i++ {
		// Three-letter alphabetic tokens waa, wab, ... wla (320 distinct).
		sentences = append(sentences, fmt.Sprintf("w%c%c.", 'a'+i/26, 'a'+i%26))
	}
	got := WordFrequencies(sentences)
	if len(got) != MaxImportWords {
		t.Fatalf("WordFrequencies returned %d words, want cap %d", len(got), MaxImportWords)
	}
}
