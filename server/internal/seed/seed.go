// Package seed embeds the built-in vocabulary and grammar content and imports
// it into SQLite idempotently.
package seed

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"sort"
	"strings"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// contentFS embeds every JSON content file and the content version marker.
// The JSON files are maintained separately from the Go code.
//
//go:embed *.json content_version.txt
var contentFS embed.FS

// PackSeed mirrors one entry of packs.json.
type PackSeed struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Level       string `json:"level"`
	SortOrder   int    `json:"sortOrder"`
}

// WordSeed mirrors one entry of words_<pack>.json. Pack code and content
// version are derived from the file name and content_version.txt.
type WordSeed struct {
	Headword     string             `json:"headword"`
	PhoneticUk   string             `json:"phoneticUk"`
	PhoneticUs   string             `json:"phoneticUs"`
	PartOfSpeech string             `json:"partOfSpeech"`
	Definitions  []model.Definition `json:"definitions"`
	Phrases      []model.Phrase     `json:"phrases"`
	Tags         []string           `json:"tags"`
	Difficulty   int                `json:"difficulty"`
	AudioURL     string             `json:"audioUrl"`
}

// GrammarSeed mirrors one entry of grammar.json.
type GrammarSeed struct {
	Level    string                 `json:"level"`
	Title    string                 `json:"title"`
	Summary  string                 `json:"summary"`
	Sections []model.GrammarSection `json:"sections"`
	Examples []model.GrammarExample `json:"examples"`
	Tips     []string               `json:"tips"`
}

// ContentVersion returns the content version from content_version.txt.
func ContentVersion() (string, error) {
	b, err := contentFS.ReadFile("content_version.txt")
	if err != nil {
		return "", fmt.Errorf("read content_version.txt: %w", err)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("content_version.txt is empty")
	}
	return v, nil
}

// Seed idempotently imports all embedded content into st.
//
// Packs are upserted by code, words by (pack_code, headword) and grammar
// points by (level, title). A row is only rewritten (and its updated_at
// advanced) when its content or version actually changed, so repeated runs on
// an unchanged content set are no-ops and clients using `since` do not
// re-download everything after a restart. The content_meta keys
// "content_version" and "grammar_version" are updated to the content version
// when the embedded content version changes (SeedVersionKey records the
// previous one). In between, pack versions and grammar_version belong to the
// admin UI and to seed rewrites, which bump them whenever content changes, so
// a restart never undoes a bump and clients always re-download changed content.
//
// Admin-managed rows (source = 'admin') are never overwritten, and rows that
// an admin soft-deleted (deleted = 1) are not restored by a reseed.
func Seed(ctx context.Context, st *store.Store) error {
	version, err := ContentVersion()
	if err != nil {
		return err
	}
	now := model.Now()
	applied, err := st.GetContentMeta(ctx, SeedVersionKey)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	// trackedBefore is false for a database seeded before versions were
	// tracked; seedAdvanced is true when this release brings new content.
	trackedBefore := !errors.Is(err, store.ErrNotFound)
	seedAdvanced := applied != version

	packSeeds, err := loadPacks()
	if err != nil {
		return err
	}
	existingPacks, err := st.ListPacks(ctx)
	if err != nil {
		return err
	}
	packByCode := make(map[string]model.WordPack, len(existingPacks))
	for _, p := range existingPacks {
		packByCode[p.Code] = p
	}
	seededPacks := make(map[string]bool, len(packSeeds))
	for _, p := range packSeeds {
		wp := model.WordPack{
			Code:        p.Code,
			Name:        p.Name,
			Description: p.Description,
			Level:       p.Level,
			SortOrder:   p.SortOrder,
			Version:     version,
			UpdatedAt:   now,
		}
		seededPacks[p.Code] = true
		if old, ok := packByCode[p.Code]; ok && !seedAdvanced {
			// Keep a version that an admin edit bumped.
			wp.Version = old.Version
		}
		if old, ok := packByCode[p.Code]; ok && packUnchanged(old, wp) {
			continue
		}
		if err := st.UpsertPack(ctx, wp); err != nil {
			return err
		}
	}

	entries, err := fs.ReadDir(contentFS, ".")
	if err != nil {
		return fmt.Errorf("read embedded content: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	changedPacks := map[string]bool{}
	for _, name := range names {
		if !strings.HasPrefix(name, "words_") || !strings.HasSuffix(name, ".json") {
			continue
		}
		packCode := strings.TrimSuffix(strings.TrimPrefix(name, "words_"), ".json")
		if !seededPacks[packCode] {
			return fmt.Errorf("seed file %s has no matching pack in packs.json", name)
		}
		words, err := loadWords(name)
		if err != nil {
			return err
		}
		existing, err := st.WordsByPack(ctx, packCode)
		if err != nil {
			return err
		}
		for _, w := range words {
			mw := model.Word{
				PackCode:     packCode,
				Headword:     w.Headword,
				PhoneticUk:   w.PhoneticUk,
				PhoneticUs:   w.PhoneticUs,
				PartOfSpeech: w.PartOfSpeech,
				Definitions:  nonNil(w.Definitions),
				Phrases:      nonNil(w.Phrases),
				Tags:         nonNil(w.Tags),
				Difficulty:   w.Difficulty,
				AudioURL:     w.AudioURL,
				Version:      version,
				UpdatedAt:    now,
			}
			if old, ok := existing[mw.Headword]; ok {
				if old.Source == model.SourceAdmin || old.Deleted {
					continue
				}
				if wordUnchanged(old, mw) {
					continue
				}
			}
			if err := st.UpsertWord(ctx, mw); err != nil {
				return err
			}
			changedPacks[packCode] = true
		}
	}

	grammarSeeds, err := loadGrammar()
	if err != nil {
		return err
	}
	existingGrammar, err := st.AllGrammar(ctx)
	if err != nil {
		return err
	}
	grammarChanged := false
	perLevelOrder := map[string]int{}
	for _, g := range grammarSeeds {
		perLevelOrder[g.Level]++
		mg := model.GrammarPoint{
			Level:     g.Level,
			Title:     g.Title,
			Summary:   g.Summary,
			Sections:  nonNil(g.Sections),
			Examples:  nonNil(g.Examples),
			Tips:      nonNil(g.Tips),
			SortOrder: perLevelOrder[g.Level],
			Version:   version,
			UpdatedAt: now,
		}
		if old, ok := existingGrammar[mg.Level+"\x00"+mg.Title]; ok {
			if old.Source == model.SourceAdmin || old.Deleted {
				continue
			}
			if grammarUnchanged(old, mg) {
				continue
			}
		}
		if err := st.UpsertGrammarPoint(ctx, mg); err != nil {
			return err
		}
		grammarChanged = true
	}

	if seedAdvanced {
		// New embedded content: every pack and the grammar set carry its version.
		if err := st.SetContentMeta(ctx, "grammar_version", version, now); err != nil {
			return err
		}
		if err := st.SetContentMeta(ctx, SeedVersionKey, version, now); err != nil {
			return err
		}
	} else {
		// Seed rows rewritten without a version change still reach clients.
		for code := range changedPacks {
			if err := st.TouchPackVersion(ctx, code, now); err != nil {
				return err
			}
		}
		if grammarChanged {
			if err := st.TouchGrammarVersion(ctx, now); err != nil {
				return err
			}
		}
	}
	if !trackedBefore {
		// Before this release an admin edit changed neither the pack version
		// nor grammar_version, so clients never downloaded such edits. Give
		// the content an admin changed a fresh version once.
		if _, err := st.TouchPacksWithAdminChanges(ctx, now); err != nil {
			return err
		}
		changed, err := st.HasAdminGrammarChanges(ctx)
		if err != nil {
			return err
		}
		if changed {
			if err := st.TouchGrammarVersion(ctx, now); err != nil {
				return err
			}
		}
	}
	if err := st.SetContentMeta(ctx, "content_version", version, now); err != nil {
		return err
	}
	return nil
}

// SeedVersionKey is the content_meta key recording the embedded content
// version applied by the previous seed run.
const SeedVersionKey = "seed_content_version"

func loadPacks() ([]PackSeed, error) {
	var packs []PackSeed
	if err := readJSON("packs.json", &packs); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, p := range packs {
		if p.Code == "" || p.Name == "" {
			return nil, fmt.Errorf("packs.json entry %d: code and name are required", i)
		}
		if seen[p.Code] {
			return nil, fmt.Errorf("packs.json: duplicate pack code %q", p.Code)
		}
		seen[p.Code] = true
	}
	return packs, nil
}

func loadWords(name string) ([]WordSeed, error) {
	var words []WordSeed
	if err := readJSON(name, &words); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, w := range words {
		if strings.TrimSpace(w.Headword) == "" {
			return nil, fmt.Errorf("%s entry %d: headword is required", name, i)
		}
		if seen[w.Headword] {
			return nil, fmt.Errorf("%s: duplicate headword %q", name, w.Headword)
		}
		seen[w.Headword] = true
	}
	return words, nil
}

func loadGrammar() ([]GrammarSeed, error) {
	var grammar []GrammarSeed
	if err := readJSON("grammar.json", &grammar); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i, g := range grammar {
		if g.Level == "" || strings.TrimSpace(g.Title) == "" {
			return nil, fmt.Errorf("grammar.json entry %d: level and title are required", i)
		}
		key := g.Level + "\x00" + g.Title
		if seen[key] {
			return nil, fmt.Errorf("grammar.json: duplicate grammar point %q (%s)", g.Title, g.Level)
		}
		seen[key] = true
	}
	return grammar, nil
}

func readJSON(name string, dst any) error {
	b, err := contentFS.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

func packUnchanged(old, next model.WordPack) bool {
	return old.Name == next.Name &&
		old.Description == next.Description &&
		old.Level == next.Level &&
		old.SortOrder == next.SortOrder &&
		old.Version == next.Version
}

func wordUnchanged(old, next model.Word) bool {
	return old.PhoneticUk == next.PhoneticUk &&
		old.PhoneticUs == next.PhoneticUs &&
		old.PartOfSpeech == next.PartOfSpeech &&
		reflect.DeepEqual(old.Definitions, next.Definitions) &&
		reflect.DeepEqual(old.Phrases, next.Phrases) &&
		reflect.DeepEqual(old.Tags, next.Tags) &&
		old.Difficulty == next.Difficulty &&
		old.AudioURL == next.AudioURL &&
		old.Version == next.Version
}

func grammarUnchanged(old, next model.GrammarPoint) bool {
	return old.Summary == next.Summary &&
		reflect.DeepEqual(old.Sections, next.Sections) &&
		reflect.DeepEqual(old.Examples, next.Examples) &&
		reflect.DeepEqual(old.Tips, next.Tips) &&
		old.SortOrder == next.SortOrder &&
		old.Version == next.Version
}

func nonNil[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}
