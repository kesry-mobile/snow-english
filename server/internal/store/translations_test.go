package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

func TestTranslationsCache(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	if _, err := st.GetTranslation(ctx, "zephyr"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetTranslation(unknown) error = %v, want ErrNotFound", err)
	}
	if err := st.UpsertTranslation(ctx, store.Translation{
		Word: "  Zephyr ", Translation: " n. 和风 ", PhoneticUk: "ˈzefə", PhoneticUs: "ˈzefər", Source: "youdao", UpdatedAt: t1,
	}); err != nil {
		t.Fatalf("UpsertTranslation: %v", err)
	}
	got, err := st.GetTranslation(ctx, "ZEPHYR")
	if err != nil {
		t.Fatalf("GetTranslation: %v", err)
	}
	if got.Word != "zephyr" || got.Translation != "n. 和风" || got.PhoneticUk != "ˈzefə" || got.PhoneticUs != "ˈzefər" ||
		got.Source != "youdao" || got.UpdatedAt != t1 {
		t.Fatalf("unexpected translation: %+v", got)
	}
	// Upsert replaces the cached row.
	if err := st.UpsertTranslation(ctx, store.Translation{
		Word: "zephyr", Translation: "n. 微风", Source: "mymemory", UpdatedAt: t2,
	}); err != nil {
		t.Fatalf("UpsertTranslation(update): %v", err)
	}
	got, err = st.GetTranslation(ctx, "zephyr")
	if err != nil {
		t.Fatalf("GetTranslation(updated): %v", err)
	}
	if got.Translation != "n. 微风" || got.PhoneticUk != "" || got.PhoneticUs != "" || got.Source != "mymemory" || got.UpdatedAt != t2 {
		t.Fatalf("unexpected updated translation: %+v", got)
	}
	// Defaults: source falls back to youdao and updated_at to now.
	if err := st.UpsertTranslation(ctx, store.Translation{Word: "quasar", Translation: "n. 类星体"}); err != nil {
		t.Fatalf("UpsertTranslation(defaults): %v", err)
	}
	got, err = st.GetTranslation(ctx, "quasar")
	if err != nil {
		t.Fatalf("GetTranslation(quasar): %v", err)
	}
	if got.Source != "youdao" || got.UpdatedAt == "" {
		t.Fatalf("defaults not applied: %+v", got)
	}
	// Validation.
	if err := st.UpsertTranslation(ctx, store.Translation{Word: "  ", Translation: "x"}); err == nil {
		t.Fatalf("UpsertTranslation(empty word) = nil error, want error")
	}
	if err := st.UpsertTranslation(ctx, store.Translation{Word: "x", Translation: "  "}); err == nil {
		t.Fatalf("UpsertTranslation(empty translation) = nil error, want error")
	}
}

func TestWordsWithEmptyTranslation(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")

	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{
		{ClientID: "a1", Word: "Zephyr", Source: "extension"},
		{ClientID: "a2", Word: "already", Translation: "已有", Source: "extension"},
		{ClientID: "a3", Word: "solar", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook(alice): %v", err)
	}
	if _, _, _, err := st.SyncWordbook(ctx, bob.ID, []model.WordbookInput{
		{ClientID: "b1", Word: "zephyr", Source: "extension"},
		{ClientID: "b2", Word: "quasar", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook(bob): %v", err)
	}

	all, err := st.WordsWithEmptyTranslation(ctx, 0, nil)
	if err != nil {
		t.Fatalf("WordsWithEmptyTranslation(all): %v", err)
	}
	wantAll := []string{"quasar", "solar", "zephyr"}
	if len(all) != len(wantAll) {
		t.Fatalf("all empty words = %v, want %v", all, wantAll)
	}
	for i, w := range wantAll {
		if all[i] != w {
			t.Fatalf("all empty words = %v, want %v", all, wantAll)
		}
	}

	aliceWords, err := st.WordsWithEmptyTranslation(ctx, alice.ID, nil)
	if err != nil || len(aliceWords) != 2 || aliceWords[0] != "solar" || aliceWords[1] != "zephyr" {
		t.Fatalf("alice empty words = %v, %v", aliceWords, err)
	}
	filtered, err := st.WordsWithEmptyTranslation(ctx, 0, []string{"Zephyr", "nope", "zephyr", " "})
	if err != nil || len(filtered) != 1 || filtered[0] != "zephyr" {
		t.Fatalf("filtered empty words = %v, %v", filtered, err)
	}
	scoped, err := st.WordsWithEmptyTranslation(ctx, alice.ID, []string{"zephyr"})
	if err != nil || len(scoped) != 1 || scoped[0] != "zephyr" {
		t.Fatalf("scoped empty words = %v, %v", scoped, err)
	}
	none, err := st.WordsWithEmptyTranslation(ctx, alice.ID, []string{"quasar"})
	if err != nil || len(none) != 0 {
		t.Fatalf("alice+quasar = %v, %v, want empty", none, err)
	}
	blank, err := st.WordsWithEmptyTranslation(ctx, 0, []string{" ", ""})
	if err != nil || len(blank) != 0 {
		t.Fatalf("blank filter = %v, %v, want empty", blank, err)
	}
}

func TestFillWordbookTranslation(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")

	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{
		{ClientID: "a1", Word: "Deployment", Source: "extension"},
		{ClientID: "a2", Word: "deployment", Translation: "已有释义", Phonetic: "/x/", Source: "extension"},
		{ClientID: "a3", Word: "other", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook(alice): %v", err)
	}
	if _, _, _, err := st.SyncWordbook(ctx, bob.ID, []model.WordbookInput{
		{ClientID: "b1", Word: "deployment", Phonetic: "/old/", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook(bob): %v", err)
	}

	// Empty translation/phonetic fields are filled; non-empty ones are kept.
	changed, err := st.FillWordbookTranslation(ctx, "deployment", "n. 部署", "dɪˈplɔɪmənt", "", t2)
	if err != nil {
		t.Fatalf("FillWordbookTranslation: %v", err)
	}
	if changed != 2 {
		t.Fatalf("changed rows = %d, want 2", changed)
	}
	aliceItems, _, err := st.ListWordbook(ctx, alice.ID, "", nil, nil, 50)
	if err != nil {
		t.Fatalf("ListWordbook(alice): %v", err)
	}
	byWord := map[string]model.WordbookItem{}
	for _, it := range aliceItems {
		byWord[it.Word] = it
	}
	filled := byWord["Deployment"]
	if filled.Translation != "n. 部署" || filled.Phonetic != "/dɪˈplɔɪmənt/" || filled.UpdatedAt != t2 {
		t.Fatalf("filled Deployment item = %+v", filled)
	}
	kept := byWord["deployment"]
	if kept.Translation != "已有释义" || kept.Phonetic != "/x/" || kept.UpdatedAt != t1 {
		t.Fatalf("non-empty fields were overwritten: %+v", kept)
	}
	other := byWord["other"]
	if other.Translation != "" || other.Phonetic != "" || other.UpdatedAt != t1 {
		t.Fatalf("unrelated word was changed: %+v", other)
	}
	bobItems, _, err := st.ListWordbook(ctx, bob.ID, "", nil, nil, 50)
	if err != nil || len(bobItems) != 1 {
		t.Fatalf("ListWordbook(bob) = %v, %v", bobItems, err)
	}
	if bobItems[0].Translation != "n. 部署" || bobItems[0].Phonetic != "/old/" || bobItems[0].UpdatedAt != t2 {
		t.Fatalf("bob item = %+v (phonetic must be kept)", bobItems[0])
	}

	// A second call changes nothing.
	changed, err = st.FillWordbookTranslation(ctx, "deployment", "n. 部署", "dɪˈplɔɪmənt", "", t3)
	if err != nil || changed != 0 {
		t.Fatalf("second FillWordbookTranslation = %d, %v, want 0", changed, err)
	}

	// US phone fallback and slash handling.
	changed, err = st.FillWordbookTranslation(ctx, "other", "adj. 其他的", "", "ˈʌðər", t3)
	if err != nil || changed != 1 {
		t.Fatalf("FillWordbookTranslation(other) = %d, %v, want 1", changed, err)
	}
	aliceItems, _, _ = st.ListWordbook(ctx, alice.ID, "", nil, nil, 50)
	for _, it := range aliceItems {
		if it.Word == "other" {
			if it.Translation != "adj. 其他的" || it.Phonetic != "/ˈʌðər/" || it.UpdatedAt != t3 {
				t.Fatalf("other item = %+v", it)
			}
		}
	}
	// Phones that already carry slashes are not double-wrapped.
	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{
		{ClientID: "a4", Word: "solar", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook(alice solar): %v", err)
	}
	if changed, err := st.FillWordbookTranslation(ctx, "solar", "adj. 太阳的", "/ˈsəʊlə/", "", t3); err != nil || changed != 1 {
		t.Fatalf("FillWordbookTranslation(solar) = %d, %v, want 1", changed, err)
	}
	aliceItems, _, _ = st.ListWordbook(ctx, alice.ID, "", nil, nil, 50)
	for _, it := range aliceItems {
		if it.Word == "solar" && it.Phonetic != "/ˈsəʊlə/" {
			t.Fatalf("solar phonetic = %q, want /ˈsəʊlə/", it.Phonetic)
		}
	}

	// Empty translation is a no-op; unknown words change nothing.
	if changed, err := st.FillWordbookTranslation(ctx, "other", "   ", "x", "y", t3); err != nil || changed != 0 {
		t.Fatalf("empty translation fill = %d, %v, want 0", changed, err)
	}
	if changed, err := st.FillWordbookTranslation(ctx, "missingword", "释义", "x", "y", t3); err != nil || changed != 0 {
		t.Fatalf("unknown word fill = %d, %v, want 0", changed, err)
	}
	if changed, err := st.FillWordbookTranslation(ctx, "  ", "释义", "x", "y", t3); err != nil || changed != 0 {
		t.Fatalf("blank word fill = %d, %v, want 0", changed, err)
	}
}
