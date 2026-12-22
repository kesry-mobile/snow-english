package seed_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/seed"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "seed-test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	return st
}

func TestSeedImportsAllContent(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	version, err := seed.ContentVersion()
	if err != nil {
		t.Fatalf("ContentVersion: %v", err)
	}
	if version == "" {
		t.Fatalf("content version is empty")
	}
	if err := seed.Seed(ctx, st); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	// Packs: all five, with counts meeting docs/design/server.md minimums.
	packs, err := st.ListPacks(ctx)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	if len(packs) < 5 {
		t.Fatalf("got %d packs, want at least 5", len(packs))
	}
	minimums := map[string]int{
		"primary": 40,
		"junior":  40,
		"senior":  40,
		"cet4":    80,
		"phrases": 40,
	}
	seen := map[string]bool{}
	totalWords := 0
	for _, p := range packs {
		seen[p.Code] = true
		if p.Name == "" || p.Description == "" || p.Level == "" {
			t.Errorf("pack %s has empty fields: %+v", p.Code, p)
		}
		if p.Version != version {
			t.Errorf("pack %s version = %q, want %q", p.Code, p.Version, version)
		}
		if p.UpdatedAt == "" {
			t.Errorf("pack %s has empty updatedAt", p.Code)
		}
		if min, ok := minimums[p.Code]; ok && p.WordCount < min {
			t.Errorf("pack %s has %d words, want at least %d", p.Code, p.WordCount, min)
		}
		totalWords += p.WordCount

		// Every word of the pack: valid fields, content version, non-null JSON arrays.
		words, _, err := st.ListWords(ctx, p.Code, nil, 0, 10000)
		if err != nil {
			t.Fatalf("ListWords(%s): %v", p.Code, err)
		}
		if len(words) != p.WordCount {
			t.Errorf("pack %s wordCount %d != listed %d", p.Code, p.WordCount, len(words))
		}
		for _, w := range words {
			if w.Headword == "" {
				t.Errorf("pack %s has a word with empty headword", p.Code)
			}
			if len(w.Definitions) == 0 {
				t.Errorf("word %s/%s has no definitions", p.Code, w.Headword)
			}
			for _, d := range w.Definitions {
				if d.Meaning == "" {
					t.Errorf("word %s/%s has a definition without meaning", p.Code, w.Headword)
				}
				if d.Pos == "" {
					t.Errorf("word %s/%s has a definition without pos", p.Code, w.Headword)
				}
			}
			if w.Version != version {
				t.Errorf("word %s/%s version = %q, want %q", p.Code, w.Headword, w.Version, version)
			}
			if w.UpdatedAt == "" {
				t.Errorf("word %s/%s has empty updatedAt", p.Code, w.Headword)
			}
			if w.Difficulty < 1 || w.Difficulty > 5 {
				t.Errorf("word %s/%s difficulty = %d, want 1-5", p.Code, w.Headword, w.Difficulty)
			}
			if w.Phrases == nil || w.Tags == nil {
				t.Errorf("word %s/%s has nil JSON arrays", p.Code, w.Headword)
			}
		}
	}
	for code := range minimums {
		if !seen[code] {
			t.Errorf("missing pack %q", code)
		}
	}
	if totalWords < 240 {
		t.Errorf("total words = %d, want at least 240", totalWords)
	}

	// Grammar: at least 20 points, at least 5 per level.
	grammarCount, err := st.CountGrammar(ctx)
	if err != nil {
		t.Fatalf("CountGrammar: %v", err)
	}
	if grammarCount < 20 {
		t.Errorf("grammar count = %d, want at least 20", grammarCount)
	}
	for _, level := range []string{"primary", "junior", "senior", "cet4"} {
		items, _, err := st.ListGrammar(ctx, level, nil, 0, 1000)
		if err != nil {
			t.Fatalf("ListGrammar(%s): %v", level, err)
		}
		if len(items) < 5 {
			t.Errorf("grammar level %s has %d points, want at least 5", level, len(items))
		}
		for _, g := range items {
			detail, err := st.GetGrammar(ctx, g.ID)
			if err != nil {
				t.Fatalf("GetGrammar(%d): %v", g.ID, err)
			}
			if len(detail.Sections) == 0 || len(detail.Examples) == 0 {
				t.Errorf("grammar %d (%s/%s) missing sections or examples", g.ID, g.Level, g.Title)
			}
			if detail.Tips == nil {
				t.Errorf("grammar %d has nil tips", g.ID)
			}
			if detail.Version != version {
				t.Errorf("grammar %d version = %q, want %q", g.ID, detail.Version, version)
			}
		}
	}

	// content_meta reflects the content version.
	cv, err := st.GetContentMeta(ctx, "content_version")
	if err != nil || cv != version {
		t.Errorf("content_version meta = %q, %v, want %q", cv, err, version)
	}
	gv, err := st.GetContentMeta(ctx, "grammar_version")
	if err != nil || gv != version {
		t.Errorf("grammar_version meta = %q, %v, want %q", gv, err, version)
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	if err := seed.Seed(ctx, st); err != nil {
		t.Fatalf("first Seed: %v", err)
	}
	wordsBefore, err := st.ListPacks(ctx)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	wordCountBefore, err := st.CountWords(ctx)
	if err != nil {
		t.Fatalf("CountWords: %v", err)
	}
	grammarBefore, err := st.CountGrammar(ctx)
	if err != nil {
		t.Fatalf("CountGrammar: %v", err)
	}
	snapshot := map[string]string{}
	grammarSnapshot := map[string]string{}
	for _, p := range wordsBefore {
		words, _, err := st.ListWords(ctx, p.Code, nil, 0, 10000)
		if err != nil {
			t.Fatalf("ListWords: %v", err)
		}
		for _, w := range words {
			snapshot[p.Code+"/"+w.Headword] = w.UpdatedAt
		}
	}
	allGrammar, err := st.AllGrammar(ctx)
	if err != nil {
		t.Fatalf("AllGrammar: %v", err)
	}
	for k, g := range allGrammar {
		grammarSnapshot[k] = g.UpdatedAt
	}
	metaBefore, err := st.GetContentMeta(ctx, "content_version")
	if err != nil {
		t.Fatalf("GetContentMeta: %v", err)
	}

	// Second run must not modify any row or timestamp.
	if err := seed.Seed(ctx, st); err != nil {
		t.Fatalf("second Seed: %v", err)
	}
	if n, _ := st.CountWords(ctx); n != wordCountBefore {
		t.Errorf("word count changed from %d to %d after reseed", wordCountBefore, n)
	}
	if n, _ := st.CountGrammar(ctx); n != grammarBefore {
		t.Errorf("grammar count changed from %d to %d after reseed", grammarBefore, n)
	}
	metaAfter, _ := st.GetContentMeta(ctx, "content_version")
	if metaAfter != metaBefore {
		t.Errorf("content_version changed from %q to %q", metaBefore, metaAfter)
	}
	changed := 0
	for _, p := range wordsBefore {
		words, _, err := st.ListWords(ctx, p.Code, nil, 0, 10000)
		if err != nil {
			t.Fatalf("ListWords: %v", err)
		}
		for _, w := range words {
			if snapshot[p.Code+"/"+w.Headword] != w.UpdatedAt {
				changed++
			}
		}
	}
	if changed != 0 {
		t.Errorf("%d words had updated_at changed by an idempotent reseed", changed)
	}
	allGrammar, err = st.AllGrammar(ctx)
	if err != nil {
		t.Fatalf("AllGrammar: %v", err)
	}
	for k, g := range allGrammar {
		if grammarSnapshot[k] != g.UpdatedAt {
			t.Errorf("grammar %q updated_at changed by an idempotent reseed", k)
		}
	}
}

func TestSeedDetectsContentChanges(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	if err := seed.Seed(ctx, st); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	packs, err := st.ListPacks(ctx)
	if err != nil || len(packs) == 0 {
		t.Fatalf("ListPacks: %v", err)
	}
	words, _, err := st.ListWords(ctx, packs[0].Code, nil, 0, 10000)
	if err != nil || len(words) == 0 {
		t.Fatalf("ListWords: %v", err)
	}

	// Simulate an older content version: the next seed run must refresh the row.
	target := words[0]
	original := target
	target.Definitions = []model.Definition{{Pos: "n.", Meaning: "旧释义"}}
	target.Version = "2000-01-01.1"
	target.UpdatedAt = "2000-01-01T00:00:00Z"
	if err := st.UpsertWord(ctx, target); err != nil {
		t.Fatalf("UpsertWord: %v", err)
	}
	if err := st.SetContentMeta(ctx, "content_version", "2000-01-01.1", "2000-01-01T00:00:00Z"); err != nil {
		t.Fatalf("SetContentMeta: %v", err)
	}

	if err := seed.Seed(ctx, st); err != nil {
		t.Fatalf("Seed after drift: %v", err)
	}
	version, _ := seed.ContentVersion()
	refreshed, err := st.GetWord(ctx, target.ID)
	if err != nil {
		t.Fatalf("GetWord: %v", err)
	}
	if refreshed.Version != version {
		t.Errorf("word version = %q, want %q after reseed", refreshed.Version, version)
	}
	if len(refreshed.Definitions) == 0 || refreshed.Definitions[0].Meaning != original.Definitions[0].Meaning {
		t.Errorf("word definitions were not refreshed: %+v", refreshed.Definitions)
	}
	if refreshed.UpdatedAt == "2000-01-01T00:00:00Z" {
		t.Errorf("refreshed word kept the stale updated_at")
	}
	meta, _ := st.GetContentMeta(ctx, "content_version")
	if meta != version {
		t.Errorf("content_version = %q, want %q", meta, version)
	}
}
