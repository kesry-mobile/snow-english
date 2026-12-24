package httpapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kesry-mobile/snow-english/server/internal/analyze"
	"github.com/kesry-mobile/snow-english/server/internal/dict"
	"github.com/kesry-mobile/snow-english/server/internal/importer"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	// knowledgeLookupWorkers is the number of concurrent dictionary lookups
	// while resolving import words.
	knowledgeLookupWorkers = 4
	// knowledgeLookupTimeout bounds a single dictionary lookup.
	knowledgeLookupTimeout = 8 * time.Second
	// knowledgeLookupOverall bounds the whole dictionary resolution phase.
	knowledgeLookupOverall = 45 * time.Second
	// knowledgeExampleMaxRunes is the maximum length of a generated example
	// sentence (the first occurrence of the word).
	knowledgeExampleMaxRunes = 200
)

// analyzeKnowledgeText splits text into paragraphs and then sentences (without
// merging sentences across paragraphs) and classifies each sentence.
func analyzeKnowledgeText(text string) []store.KnowledgeSentenceInput {
	out := []store.KnowledgeSentenceInput{}
	for _, paragraph := range importer.SplitParagraphs(text) {
		for _, sentence := range analyze.SplitSentences(paragraph) {
			grammar := analyze.DetectGrammar(sentence)
			words := analyze.ExtractWords(sentence)
			if grammar == nil {
				grammar = []model.GrammarHit{}
			}
			if words == nil {
				words = []string{}
			}
			out = append(out, store.KnowledgeSentenceInput{
				Text:      sentence,
				Kind:      analyze.ClassifySentence(sentence),
				WordCount: analyze.SentenceWordCount(sentence),
				Grammar:   grammar,
				Words:     words,
			})
		}
	}
	return out
}

// sentenceTexts returns the text of every analyzed sentence in order.
func sentenceTexts(sentences []store.KnowledgeSentenceInput) []string {
	out := make([]string, len(sentences))
	for i, s := range sentences {
		out[i] = s.Text
	}
	return out
}

// truncateRunes trims s and cuts it to at most max runes.
func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// resolveKnowledgeWords resolves definitions for the candidate words of an
// import. For each word it tries, in order: an existing visible words row
// (seed rows first), the word_translations cache, and finally the online
// dictionary (4 concurrent lookups, 8s each, 45s overall). Successful
// dictionary results are cached in word_translations. Words that cannot be
// resolved are skipped and counted.
func (s *Server) resolveKnowledgeWords(ctx context.Context, entries []analyze.WordFrequency) ([]store.KnowledgeWordInput, int, error) {
	if len(entries) == 0 {
		return []store.KnowledgeWordInput{}, 0, nil
	}
	headwords := make([]string, 0, len(entries))
	for _, e := range entries {
		headwords = append(headwords, e.Word)
	}
	existing, err := s.store.FindWordsByHeadword(ctx, headwords)
	if err != nil {
		return nil, 0, err
	}

	byWord := make(map[string]store.KnowledgeWordInput, len(entries))
	pending := make([]analyze.WordFrequency, 0, len(entries))
	for _, e := range entries {
		if w, ok := existing[e.Word]; ok && len(w.Definitions) > 0 {
			byWord[e.Word] = store.KnowledgeWordInput{
				Headword:      e.Word,
				Frequency:     e.Frequency,
				FirstSentence: e.FirstSentence,
				PhoneticUk:    w.PhoneticUk,
				PhoneticUs:    w.PhoneticUs,
				PartOfSpeech:  w.PartOfSpeech,
				Definitions:   w.Definitions,
			}
			continue
		}
		t, terr := s.store.GetTranslation(ctx, e.Word)
		if terr == nil && strings.TrimSpace(t.Translation) != "" {
			byWord[e.Word] = translationWordInput(e, t)
			continue
		}
		if terr != nil && !errors.Is(terr, store.ErrNotFound) {
			return nil, 0, fmt.Errorf("lookup translation for %s: %w", e.Word, terr)
		}
		pending = append(pending, e)
	}

	skipped := 0
	if len(pending) > 0 {
		words := make([]string, len(pending))
		for i, e := range pending {
			words[i] = e.Word
		}
		results := lookupWords(ctx, s.lookup, words)
		now := model.Now()
		for _, e := range pending {
			res, ok := results[e.Word]
			translation := strings.TrimSpace(res.Translation)
			if !ok || translation == "" {
				skipped++
				continue
			}
			source := strings.TrimSpace(res.Source)
			if source == "" {
				source = dict.SourceYoudao
			}
			if cerr := s.store.UpsertTranslation(ctx, store.Translation{
				Word:        e.Word,
				Translation: translation,
				PhoneticUk:  res.PhoneticUk,
				PhoneticUs:  res.PhoneticUs,
				Source:      source,
				UpdatedAt:   now,
			}); cerr != nil {
				// A cache write failure must not discard a usable definition.
				s.log.Warn("cache knowledge translation", "word", e.Word, "error", cerr)
			}
			byWord[e.Word] = dictWordInput(e, translation, res.PhoneticUk, res.PhoneticUs)
		}
	}

	resolved := make([]store.KnowledgeWordInput, 0, len(byWord))
	for _, e := range entries {
		if w, ok := byWord[e.Word]; ok {
			resolved = append(resolved, w)
		}
	}
	return resolved, skipped, nil
}

// translationWordInput builds a word entry from a cached translation. The
// cached translation may carry a part-of-speech prefix (for example
// "n. 部署"); it is used verbatim as the meaning.
func translationWordInput(e analyze.WordFrequency, t store.Translation) store.KnowledgeWordInput {
	return store.KnowledgeWordInput{
		Headword:      e.Word,
		Frequency:     e.Frequency,
		FirstSentence: e.FirstSentence,
		PhoneticUk:    t.PhoneticUk,
		PhoneticUs:    t.PhoneticUs,
		Definitions: []model.Definition{{
			Pos:       "",
			Meaning:   strings.TrimSpace(t.Translation),
			Example:   truncateRunes(e.FirstSentence, knowledgeExampleMaxRunes),
			ExampleZh: "",
		}},
	}
}

// dictWordInput builds a word entry from a dictionary lookup result.
func dictWordInput(e analyze.WordFrequency, translation, phoneticUk, phoneticUs string) store.KnowledgeWordInput {
	return store.KnowledgeWordInput{
		Headword:      e.Word,
		Frequency:     e.Frequency,
		FirstSentence: e.FirstSentence,
		PhoneticUk:    strings.TrimSpace(phoneticUk),
		PhoneticUs:    strings.TrimSpace(phoneticUs),
		Definitions: []model.Definition{{
			Pos:       "",
			Meaning:   strings.TrimSpace(translation),
			Example:   truncateRunes(e.FirstSentence, knowledgeExampleMaxRunes),
			ExampleZh: "",
		}},
	}
}

// lookupWords performs dictionary lookups with bounded concurrency (4
// workers), an 8s per-lookup timeout and a 45s overall deadline. Words that
// fail or time out are omitted from the returned map.
func lookupWords(parent context.Context, lookup dict.LookupFunc, words []string) map[string]dict.Result {
	results := make(map[string]dict.Result)
	if lookup == nil || len(words) == 0 {
		return results
	}
	ctx, cancel := context.WithTimeout(parent, knowledgeLookupOverall)
	defer cancel()

	jobs := make(chan string)
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	workers := knowledgeLookupWorkers
	if workers > len(words) {
		workers = len(words)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for word := range jobs {
				if ctx.Err() != nil {
					continue
				}
				callCtx, callCancel := context.WithTimeout(ctx, knowledgeLookupTimeout)
				res, err := lookup(callCtx, word)
				callCancel()
				if err != nil || strings.TrimSpace(res.Translation) == "" {
					continue
				}
				mu.Lock()
				results[word] = res
				mu.Unlock()
			}
		}()
	}
	for _, word := range words {
		select {
		case <-ctx.Done():
			// Overall deadline reached: keep draining without new lookups.
		case jobs <- word:
		}
	}
	close(jobs)
	wg.Wait()
	return results
}
