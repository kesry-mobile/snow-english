package store_test

import (
	"context"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

func packVersion(t *testing.T, st *store.Store, code string) string {
	t.Helper()
	p, err := st.GetPack(context.Background(), code)
	if err != nil {
		t.Fatalf("GetPack(%s): %v", code, err)
	}
	return p.Version
}

func grammarVersion(t *testing.T, st *store.Store) string {
	t.Helper()
	v, err := st.GetContentMeta(context.Background(), "grammar_version")
	if err != nil {
		t.Fatalf("GetContentMeta(grammar_version): %v", err)
	}
	return v
}

// Admin edits must change the pack version and grammar_version: Android only
// downloads a pack again (or refreshes grammar) when they differ from the
// versions it stored.
func TestAdminContentEditsAdvanceVersions(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	for _, code := range []string{"pack-a", "pack-b"} {
		if err := st.UpsertPack(ctx, model.WordPack{Code: code, Name: code, Level: "primary", Version: "seed-1", UpdatedAt: t1}); err != nil {
			t.Fatalf("UpsertPack(%s): %v", code, err)
		}
	}
	if err := st.SetContentMeta(ctx, "grammar_version", "seed-1", t1); err != nil {
		t.Fatalf("SetContentMeta: %v", err)
	}

	word := model.Word{
		PackCode: "pack-a", Headword: "apple", PartOfSpeech: "n.",
		Definitions: []model.Definition{{Pos: "n.", Meaning: "苹果"}}, Difficulty: 1,
	}
	created, err := st.CreateAdminWord(ctx, word, "seed-1", "2026-12-24T08:00:00Z")
	if err != nil {
		t.Fatalf("CreateAdminWord: %v", err)
	}
	if got := packVersion(t, st, "pack-a"); got != "2026-12-24T08:00:00Z" {
		t.Errorf("pack-a version after create = %q, want the edit time", got)
	}
	if got := packVersion(t, st, "pack-b"); got != "seed-1" {
		t.Errorf("pack-b version = %q, want untouched %q", got, "seed-1")
	}
	// A conflicting create changes nothing.
	if _, err := st.CreateAdminWord(ctx, word, "seed-1", "2026-12-24T09:00:00Z"); err != store.ErrConflict {
		t.Fatalf("duplicate CreateAdminWord error = %v, want ErrConflict", err)
	}
	if got := packVersion(t, st, "pack-a"); got != "2026-12-24T08:00:00Z" {
		t.Errorf("pack-a version after rejected create = %q", got)
	}

	// A second edit within the same second still yields a different version.
	edited := word
	edited.Definitions = []model.Definition{{Pos: "n.", Meaning: "苹果（修订）"}}
	if _, err := st.UpdateAdminWord(ctx, created.ID, edited, "seed-1", "2026-12-24T08:00:00Z"); err != nil {
		t.Fatalf("UpdateAdminWord: %v", err)
	}
	if got := packVersion(t, st, "pack-a"); got != "2026-12-24T08:00:01Z" {
		t.Errorf("pack-a version after same-second edit = %q, want 2026-12-24T08:00:01Z", got)
	}

	// Moving the word to another pack changes both packs.
	moved := edited
	moved.PackCode = "pack-b"
	if _, err := st.UpdateAdminWord(ctx, created.ID, moved, "seed-1", "2026-12-24T08:00:02Z"); err != nil {
		t.Fatalf("UpdateAdminWord(move): %v", err)
	}
	if got := packVersion(t, st, "pack-a"); got != "2026-12-24T08:00:02Z" {
		t.Errorf("pack-a version after move = %q", got)
	}
	if got := packVersion(t, st, "pack-b"); got != "2026-12-24T08:00:02Z" {
		t.Errorf("pack-b version after move = %q", got)
	}

	// Deleting the word changes the pack it was in.
	if err := st.DeleteAdminWord(ctx, created.ID, "2026-12-24T08:00:03Z"); err != nil {
		t.Fatalf("DeleteAdminWord: %v", err)
	}
	if got := packVersion(t, st, "pack-b"); got != "2026-12-24T08:00:03Z" {
		t.Errorf("pack-b version after delete = %q", got)
	}
	if got := packVersion(t, st, "pack-a"); got != "2026-12-24T08:00:02Z" {
		t.Errorf("pack-a version = %q, want untouched after the word left", got)
	}

	// Grammar: create, update and delete each advance grammar_version.
	point := model.GrammarPoint{
		Level: "primary", Title: "一般现在时", Summary: "表示 habitual 动作",
		Sections: []model.GrammarSection{{Heading: "用法", Body: "动词用原形。"}},
	}
	createdGrammar, err := st.CreateAdminGrammar(ctx, point, "seed-1", "2026-12-24T08:00:00Z")
	if err != nil {
		t.Fatalf("CreateAdminGrammar: %v", err)
	}
	if got := grammarVersion(t, st); got != "2026-12-24T08:00:00Z" {
		t.Errorf("grammar_version after create = %q", got)
	}
	createdGrammar.Summary = "表示习惯性动作"
	if _, err := st.UpdateAdminGrammar(ctx, createdGrammar.ID, createdGrammar.GrammarPoint, "seed-1", "2026-12-24T08:00:00Z"); err != nil {
		t.Fatalf("UpdateAdminGrammar: %v", err)
	}
	if got := grammarVersion(t, st); got != "2026-12-24T08:00:01Z" {
		t.Errorf("grammar_version after update = %q", got)
	}
	if err := st.DeleteAdminGrammar(ctx, createdGrammar.ID, "2026-12-24T08:05:00Z"); err != nil {
		t.Fatalf("DeleteAdminGrammar: %v", err)
	}
	if got := grammarVersion(t, st); got != "2026-12-24T08:05:00Z" {
		t.Errorf("grammar_version after delete = %q", got)
	}
}

func TestTouchVersionsWithUnknownPackAndClockSkew(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	// A pack that does not exist is ignored instead of failing the edit.
	if err := st.TouchPackVersion(ctx, "missing", "2026-12-24T08:00:00Z"); err != nil {
		t.Fatalf("TouchPackVersion(missing): %v", err)
	}
	// grammar_version may not exist yet on an old database.
	if err := st.TouchGrammarVersion(ctx, "2026-12-24T08:00:00Z"); err != nil {
		t.Fatalf("TouchGrammarVersion without a stored version: %v", err)
	}
	if got := grammarVersion(t, st); got != "2026-12-24T08:00:00Z" {
		t.Errorf("grammar_version = %q", got)
	}
	// A version ahead of the clock still moves forward instead of going back.
	if err := st.TouchGrammarVersion(ctx, "2026-12-24T07:00:00Z"); err != nil {
		t.Fatalf("TouchGrammarVersion: %v", err)
	}
	if got := grammarVersion(t, st); got != "2026-12-24T08:00:01Z" {
		t.Errorf("grammar_version = %q, want one second past the stored version", got)
	}
}
