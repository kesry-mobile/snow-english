package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	t1 = "2026-01-01T00:00:00Z"
	t2 = "2026-01-02T00:00:00Z"
	t3 = "2026-01-03T00:00:00Z"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "store-test.db"))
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

func mustUser(t *testing.T, st *store.Store, username string) model.User {
	t.Helper()
	u, err := st.CreateUser(context.Background(), username, "hash", username)
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", username, err)
	}
	return u
}

func sampleWord(pack, headword, updatedAt string, difficulty int) model.Word {
	return model.Word{
		PackCode:     pack,
		Headword:     headword,
		PhoneticUk:   "/ˈtest/",
		PhoneticUs:   "/ˈtest/",
		PartOfSpeech: "n.",
		Definitions: []model.Definition{
			{Pos: "n.", Meaning: "测试", Example: "This is a test.", ExampleZh: "这是一个测试。"},
		},
		Phrases:    []model.Phrase{},
		Tags:       []string{pack, "core"},
		Difficulty: difficulty,
		Version:    "2026-01-01.1",
		UpdatedAt:  updatedAt,
	}
}

func TestUserLifecycle(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	u, err := st.CreateUser(ctx, "alice", "hash1", "Alice")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.ID <= 0 || u.Username != "alice" || u.DisplayName != "Alice" || u.DailyGoal != model.DefaultDailyGoal {
		t.Fatalf("unexpected new user: %+v", u)
	}
	if u.CreatedAt == "" || u.UpdatedAt == "" {
		t.Fatalf("timestamps must be set: %+v", u)
	}
	if _, err := st.CreateUser(ctx, "alice", "hash2", "Other"); !errors.Is(err, store.ErrUsernameTaken) {
		t.Fatalf("duplicate username error = %v, want ErrUsernameTaken", err)
	}

	byName, err := st.GetUserByUsername(ctx, "alice")
	if err != nil || byName.ID != u.ID || byName.PasswordHash != "hash1" {
		t.Fatalf("GetUserByUsername = %+v, %v", byName, err)
	}
	if _, err := st.GetUserByUsername(ctx, "nobody"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown username error = %v, want ErrNotFound", err)
	}
	if _, err := st.GetUserByID(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown id error = %v, want ErrNotFound", err)
	}

	// Partial updates only touch provided fields.
	name := "Alice W"
	updated, err := st.UpdateUser(ctx, u.ID, &name, nil)
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if updated.DisplayName != "Alice W" || updated.DailyGoal != model.DefaultDailyGoal {
		t.Fatalf("unexpected update: %+v", updated)
	}
	goal := 35
	updated, err = st.UpdateUser(ctx, u.ID, nil, &goal)
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if updated.DisplayName != "Alice W" || updated.DailyGoal != 35 {
		t.Fatalf("unexpected update: %+v", updated)
	}
	if _, err := st.UpdateUser(ctx, 9999, &name, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateUser unknown error = %v, want ErrNotFound", err)
	}
	count, err := st.UserCount(ctx)
	if err != nil || count != 1 {
		t.Fatalf("UserCount = %d, %v", count, err)
	}
}

func TestPackWordsPaginationAndSince(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	pack := model.WordPack{
		Code: "primary", Name: "小学核心词", Description: "小学阶段高频基础单词",
		Level: "primary", Version: "v1", SortOrder: 1, UpdatedAt: t1,
	}
	if err := st.UpsertPack(ctx, pack); err != nil {
		t.Fatalf("UpsertPack: %v", err)
	}
	for _, hw := range []string{"one", "two", "three"} {
		if err := st.UpsertWord(ctx, sampleWord("primary", hw, t1, 1)); err != nil {
			t.Fatalf("UpsertWord: %v", err)
		}
	}
	for _, hw := range []string{"four", "five"} {
		if err := st.UpsertWord(ctx, sampleWord("primary", hw, t2, 2)); err != nil {
			t.Fatalf("UpsertWord: %v", err)
		}
	}

	packs, err := st.ListPacks(ctx)
	if err != nil || len(packs) != 1 {
		t.Fatalf("ListPacks = %v, %v", packs, err)
	}
	if packs[0].WordCount != 5 || packs[0].Version != "v1" || packs[0].SortOrder != 1 {
		t.Fatalf("unexpected pack: %+v", packs[0])
	}
	if ok, err := st.PackExists(ctx, "primary"); err != nil || !ok {
		t.Fatalf("PackExists(primary) = %v, %v", ok, err)
	}
	if ok, err := st.PackExists(ctx, "missing"); err != nil || ok {
		t.Fatalf("PackExists(missing) = %v, %v", ok, err)
	}
	if _, err := st.GetPack(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetPack(missing) error = %v, want ErrNotFound", err)
	}

	// Paginate through every word with limit 2.
	var (
		ids    []int64
		after  int64
		pages  int
		hasMor bool
	)
	for {
		items, more, err := st.ListWords(ctx, "primary", nil, after, 2)
		if err != nil {
			t.Fatalf("ListWords: %v", err)
		}
		pages++
		if len(items) > 2 {
			t.Fatalf("page returned %d items, want <= 2", len(items))
		}
		for _, w := range items {
			ids = append(ids, w.ID)
		}
		hasMor = more
		if !more {
			break
		}
		after = items[len(items)-1].ID
		if pages > 10 {
			t.Fatalf("pagination did not terminate")
		}
	}
	if len(ids) != 5 || pages != 3 || hasMor {
		t.Fatalf("collected %d ids over %d pages, hasMore=%v", len(ids), pages, hasMor)
	}
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			t.Fatalf("ids must be strictly ascending: %v", ids)
		}
	}

	// since is a strict lower bound on updated_at.
	since := t1
	items, more, err := st.ListWords(ctx, "primary", &since, 0, 10)
	if err != nil {
		t.Fatalf("ListWords since: %v", err)
	}
	if len(items) != 2 || more {
		t.Fatalf("since %s returned %d items (more=%v), want 2", t1, len(items), more)
	}
	for _, w := range items {
		if w.UpdatedAt != t2 {
			t.Fatalf("word %s has updatedAt %s, want %s", w.Headword, w.UpdatedAt, t2)
		}
	}
	if items[0].Headword != "four" || items[1].Headword != "five" {
		t.Fatalf("unexpected since results: %+v", items)
	}
	if items[0].Phrases == nil || items[0].Tags == nil || len(items[0].Definitions) != 1 {
		t.Fatalf("JSON fields were not decoded: %+v", items[0])
	}

	// Unknown pack yields an empty page, not an error.
	if items, _, err := st.ListWords(ctx, "missing", nil, 0, 10); err != nil || len(items) != 0 {
		t.Fatalf("ListWords(missing) = %v, %v", items, err)
	}

	// GetWord.
	first := items[0]
	got, err := st.GetWord(ctx, first.ID)
	if err != nil || got.Headword != first.Headword {
		t.Fatalf("GetWord = %+v, %v", got, err)
	}
	if _, err := st.GetWord(ctx, 999999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetWord(unknown) error = %v, want ErrNotFound", err)
	}

	// Upsert by (pack_code, headword) updates in place and keeps created_at.
	updated := sampleWord("primary", "one", t3, 4)
	updated.Definitions[0].Meaning = "一"
	updated.Definitions[0].Example = "One apple."
	if err := st.UpsertWord(ctx, updated); err != nil {
		t.Fatalf("UpsertWord update: %v", err)
	}
	if n, err := st.CountWords(ctx); err != nil || n != 5 {
		t.Fatalf("CountWords = %d, %v, want 5", n, err)
	}
	var createdAt, updatedAt string
	one, err := st.GetWord(ctx, ids[0])
	if err != nil {
		t.Fatalf("GetWord(one): %v", err)
	}
	if len(one.Definitions) != 1 || one.Definitions[0].Meaning != "一" || one.Difficulty != 4 || one.UpdatedAt != t3 {
		t.Fatalf("word was not updated: %+v", one)
	}
	if err := st.DB().QueryRowContext(ctx, `SELECT created_at, updated_at FROM words WHERE id = ?`, ids[0]).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatalf("select word timestamps: %v", err)
	}
	if createdAt != t1 {
		t.Fatalf("created_at = %s, want %s (preserved on update)", createdAt, t1)
	}
	if updatedAt != t3 {
		t.Fatalf("updated_at = %s, want %s", updatedAt, t3)
	}
	var definitionsJSON string
	if err := st.DB().QueryRowContext(ctx, `SELECT definitions_json FROM words WHERE id = ?`, ids[0]).Scan(&definitionsJSON); err != nil {
		t.Fatalf("select definitions_json: %v", err)
	}
	if !strings.Contains(definitionsJSON, "One apple.") || !strings.Contains(definitionsJSON, "一") {
		t.Fatalf("definitions_json not updated: %s", definitionsJSON)
	}

	since2 := t2
	items, _, err = st.ListWords(ctx, "primary", &since2, 0, 10)
	if err != nil {
		t.Fatalf("ListWords since t2: %v", err)
	}
	if len(items) != 1 || items[0].Headword != "one" {
		t.Fatalf("since %s = %+v, want only the updated word", t2, items)
	}

	byHeadword, err := st.WordsByPack(ctx, "primary")
	if err != nil || len(byHeadword) != 5 {
		t.Fatalf("WordsByPack = %d entries, %v", len(byHeadword), err)
	}
}

func TestGrammarQueries(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	points := []model.GrammarPoint{
		{Level: "primary", Title: "一般现在时", Summary: "s1", Sections: []model.GrammarSection{{Heading: "h1", Body: "b1"}}, Examples: []model.GrammarExample{{En: "e1", Zh: "z1"}}, Tips: []string{"tip1"}, SortOrder: 1, Version: "v1", UpdatedAt: t1},
		{Level: "primary", Title: "一般过去时", Summary: "s2", Sections: []model.GrammarSection{{Heading: "h2", Body: "b2"}}, Examples: []model.GrammarExample{{En: "e2", Zh: "z2"}}, Tips: []string{}, SortOrder: 2, Version: "v1", UpdatedAt: t1},
		{Level: "junior", Title: "一般现在时", Summary: "s3", Sections: []model.GrammarSection{{Heading: "h3", Body: "b3"}}, Examples: []model.GrammarExample{{En: "e3", Zh: "z3"}}, Tips: []string{}, SortOrder: 1, Version: "v1", UpdatedAt: t1},
		{Level: "junior", Title: "宾语从句", Summary: "s4", Sections: []model.GrammarSection{{Heading: "h4", Body: "b4"}}, Examples: []model.GrammarExample{{En: "e4", Zh: "z4"}}, Tips: []string{}, SortOrder: 2, Version: "v1", UpdatedAt: t2},
	}
	for _, g := range points {
		if err := st.UpsertGrammarPoint(ctx, g); err != nil {
			t.Fatalf("UpsertGrammarPoint: %v", err)
		}
	}
	if n, err := st.CountGrammar(ctx); err != nil || n != 4 {
		t.Fatalf("CountGrammar = %d, %v, want 4", n, err)
	}

	// Pagination with limit 2.
	page1, more, err := st.ListGrammar(ctx, "", nil, 0, 2)
	if err != nil || len(page1) != 2 || !more {
		t.Fatalf("ListGrammar page1 = %d items, more=%v, err=%v", len(page1), more, err)
	}
	page2, more, err := st.ListGrammar(ctx, "", nil, page1[len(page1)-1].ID, 2)
	if err != nil || len(page2) != 2 || more {
		t.Fatalf("ListGrammar page2 = %d items, more=%v, err=%v", len(page2), more, err)
	}

	primary, more, err := st.ListGrammar(ctx, "primary", nil, 0, 10)
	if err != nil || len(primary) != 2 || more {
		t.Fatalf("ListGrammar(primary) = %d items, more=%v, err=%v", len(primary), more, err)
	}
	for _, g := range primary {
		if g.Level != "primary" {
			t.Fatalf("level filter leaked %q", g.Level)
		}
	}

	since := t1
	recent, _, err := st.ListGrammar(ctx, "", &since, 0, 10)
	if err != nil || len(recent) != 1 || recent[0].Title != "宾语从句" {
		t.Fatalf("ListGrammar since t1 = %+v, %v", recent, err)
	}

	// Same title in another level is a distinct row; same (level,title) updates.
	if err := st.UpsertGrammarPoint(ctx, model.GrammarPoint{
		Level: "primary", Title: "一般现在时", Summary: "updated", Sections: []model.GrammarSection{{Heading: "h", Body: "b"}},
		Examples: []model.GrammarExample{{En: "e", Zh: "z"}}, Tips: []string{}, SortOrder: 1, Version: "v1", UpdatedAt: t3,
	}); err != nil {
		t.Fatalf("UpsertGrammarPoint update: %v", err)
	}
	if n, _ := st.CountGrammar(ctx); n != 4 {
		t.Fatalf("CountGrammar after update = %d, want 4", n)
	}
	detail, err := st.GetGrammar(ctx, page1[0].ID)
	if err != nil {
		t.Fatalf("GetGrammar: %v", err)
	}
	if detail.Summary != "updated" || detail.UpdatedAt != t3 || detail.Title != "一般现在时" {
		t.Fatalf("unexpected grammar detail: %+v", detail)
	}
	if len(detail.Sections) != 1 || detail.Sections[0].Heading != "h" {
		t.Fatalf("grammar sections not updated: %+v", detail.Sections)
	}
	if _, err := st.GetGrammar(ctx, 999999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetGrammar(unknown) error = %v, want ErrNotFound", err)
	}
	all, err := st.AllGrammar(ctx)
	if err != nil || len(all) != 4 {
		t.Fatalf("AllGrammar = %d entries, %v", len(all), err)
	}
}

func TestContentMetaOnlyAdvancesOnChange(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	if _, err := st.GetContentMeta(ctx, "content_version"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing meta error = %v, want ErrNotFound", err)
	}
	if err := st.SetContentMeta(ctx, "content_version", "v1", t1); err != nil {
		t.Fatalf("SetContentMeta: %v", err)
	}
	if v, err := st.GetContentMeta(ctx, "content_version"); err != nil || v != "v1" {
		t.Fatalf("GetContentMeta = %q, %v", v, err)
	}
	// Rewriting the same value with a later timestamp must not bump updated_at.
	if err := st.SetContentMeta(ctx, "content_version", "v1", t2); err != nil {
		t.Fatalf("SetContentMeta same: %v", err)
	}
	var updatedAt string
	if err := st.DB().QueryRowContext(ctx, `SELECT updated_at FROM content_meta WHERE key = 'content_version'`).Scan(&updatedAt); err != nil {
		t.Fatalf("select content meta: %v", err)
	}
	if updatedAt != t1 {
		t.Fatalf("updated_at = %s, want %s (unchanged)", updatedAt, t1)
	}
	if err := st.SetContentMeta(ctx, "content_version", "v2", t3); err != nil {
		t.Fatalf("SetContentMeta change: %v", err)
	}
	if v, _ := st.GetContentMeta(ctx, "content_version"); v != "v2" {
		t.Fatalf("content version = %q, want v2", v)
	}
	if err := st.DB().QueryRowContext(ctx, `SELECT updated_at FROM content_meta WHERE key = 'content_version'`).Scan(&updatedAt); err != nil {
		t.Fatalf("select content meta: %v", err)
	}
	if updatedAt != t3 {
		t.Fatalf("updated_at = %s, want %s after change", updatedAt, t3)
	}
}

func TestWordbookSyncIdempotent(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	user := mustUser(t, st, "alice")
	other := mustUser(t, st, "bob")

	items := []model.WordbookInput{
		{ClientID: "c1", Word: "abandon", Translation: "放弃", Phonetic: "/əˈbændən/", Context: "They abandoned the plan.", SourceURL: "https://example.com/a", Source: "extension", CapturedAt: t1},
		{ClientID: "c2", Word: "benefit", Translation: "好处", Source: "app"},
	}
	accepted, duplicates, results, err := st.SyncWordbook(ctx, user.ID, items, t1)
	if err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
	if accepted != 2 || duplicates != 0 || len(results) != 2 {
		t.Fatalf("accepted=%d duplicates=%d results=%+v", accepted, duplicates, results)
	}
	for i, r := range results {
		if r.ClientID != items[i].ClientID || r.Status != "new" || r.ID <= 0 {
			t.Fatalf("unexpected result %d: %+v", i, r)
		}
	}

	// Replaying the same batch is a no-op.
	accepted, duplicates, results, err = st.SyncWordbook(ctx, user.ID, items, t2)
	if err != nil {
		t.Fatalf("SyncWordbook replay: %v", err)
	}
	if accepted != 0 || duplicates != 2 {
		t.Fatalf("replay accepted=%d duplicates=%d, want 0/2", accepted, duplicates)
	}
	for i, r := range results {
		if r.Status != "duplicate" || r.ID <= 0 || r.ClientID != items[i].ClientID {
			t.Fatalf("unexpected replay result %d: %+v", i, r)
		}
	}
	all, _, err := st.ListWordbook(ctx, user.ID, "", nil, nil, 50)
	if err != nil || len(all) != 2 {
		t.Fatalf("ListWordbook = %d items, %v", len(all), err)
	}
	if all[0].UpdatedAt != t1 {
		t.Fatalf("duplicate sync must not touch updated_at: %s", all[0].UpdatedAt)
	}
	if all[0].Source != "extension" || all[1].Source != "app" || all[0].Status != "new" || all[0].CreatedAt != t1 {
		t.Fatalf("unexpected wordbook items: %+v", all)
	}

	// Same clientId twice inside one batch: first accepted, second duplicate.
	accepted, duplicates, results, err = st.SyncWordbook(ctx, user.ID, []model.WordbookInput{
		{ClientID: "c3", Word: "capture"},
		{ClientID: "c3", Word: "capture"},
	}, t2)
	if err != nil {
		t.Fatalf("SyncWordbook batch duplicate: %v", err)
	}
	if accepted != 1 || duplicates != 1 {
		t.Fatalf("batch duplicate accepted=%d duplicates=%d, want 1/1", accepted, duplicates)
	}
	if results[0].Status != "new" || results[1].Status != "duplicate" || results[0].ID != results[1].ID {
		t.Fatalf("unexpected batch results: %+v", results)
	}

	// The same clientId under a different user is independent.
	accepted, duplicates, _, err = st.SyncWordbook(ctx, other.ID, items[:1], t1)
	if err != nil || accepted != 1 || duplicates != 0 {
		t.Fatalf("other user sync accepted=%d duplicates=%d err=%v", accepted, duplicates, err)
	}

	// Status filter + patch.
	first := all[0]
	patched, err := st.UpdateWordbookStatus(ctx, user.ID, first.ID, "mastered", t3)
	if err != nil {
		t.Fatalf("UpdateWordbookStatus: %v", err)
	}
	if patched.Status != "mastered" || patched.UpdatedAt != t3 || patched.CreatedAt != t1 {
		t.Fatalf("unexpected patched item: %+v", patched)
	}
	mastered, _, err := st.ListWordbook(ctx, user.ID, "mastered", nil, nil, 50)
	if err != nil || len(mastered) != 1 || mastered[0].ID != first.ID {
		t.Fatalf("status filter = %+v, %v", mastered, err)
	}
	if _, err := st.UpdateWordbookStatus(ctx, other.ID, first.ID, "learning", t3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-user update error = %v, want ErrNotFound", err)
	}
	if _, err := st.GetWordbookItem(ctx, other.ID, first.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-user get error = %v, want ErrNotFound", err)
	}

	// Cursor pagination ordered by (updated_at, id).
	page1, more, err := st.ListWordbook(ctx, user.ID, "", nil, nil, 2)
	if err != nil || len(page1) != 2 || !more {
		t.Fatalf("page1 = %d items, more=%v, err=%v", len(page1), more, err)
	}
	last := page1[len(page1)-1]
	page2, more, err := st.ListWordbook(ctx, user.ID, "", nil, &store.Cursor{UpdatedAt: last.UpdatedAt, ID: last.ID}, 2)
	if err != nil || len(page2) != 1 || more {
		t.Fatalf("page2 = %d items, more=%v, err=%v", len(page2), more, err)
	}
	if page2[0].ID == page1[0].ID || page2[0].ID == page1[1].ID {
		t.Fatalf("cursor pagination repeated an item")
	}

	// since returns only rows updated after the timestamp.
	since := t1
	recent, _, err := st.ListWordbook(ctx, user.ID, "", &since, nil, 50)
	if err != nil {
		t.Fatalf("ListWordbook since: %v", err)
	}
	if len(recent) != 2 {
		t.Fatalf("since %s returned %d items, want 2", t1, len(recent))
	}
	for _, it := range recent {
		if it.UpdatedAt <= t1 {
			t.Fatalf("since filter leaked item %+v", it)
		}
	}
}

func TestProgressSyncAndList(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	user := mustUser(t, st, "alice")
	other := mustUser(t, st, "bob")
	last := t1
	items := []model.ProgressInput{
		{WordID: 1, State: "learning", DueAt: t1, IntervalDays: 1, Ease: 2.5, Repetitions: 1, Lapses: 0, LastReviewedAt: &last},
		{WordID: 2, State: "review", DueAt: t2, IntervalDays: 3, Ease: 2.5, Repetitions: 2, Lapses: 0},
		{WordID: 3, State: "mastered", DueAt: t1, IntervalDays: 10, Ease: 2.5, Repetitions: 5, Lapses: 1},
	}
	accepted, err := st.SyncProgress(ctx, user.ID, items, t1)
	if err != nil || accepted != 3 {
		t.Fatalf("SyncProgress accepted=%d err=%v", accepted, err)
	}
	list, more, err := st.ListProgress(ctx, user.ID, nil, nil, 50)
	if err != nil || len(list) != 3 || more {
		t.Fatalf("ListProgress = %d items, more=%v, err=%v", len(list), more, err)
	}
	if list[0].WordID != 1 || list[1].WordID != 2 || list[2].WordID != 3 {
		t.Fatalf("progress not ordered by (updated_at, word_id): %+v", list)
	}
	if list[0].LastReviewedAt == nil || *list[0].LastReviewedAt != t1 {
		t.Fatalf("lastReviewedAt not round-tripped: %+v", list[0])
	}
	if list[1].LastReviewedAt != nil {
		t.Fatalf("missing lastReviewedAt should stay nil: %+v", list[1])
	}

	// Upsert by (user_id, word_id) updates in place.
	updated := model.ProgressInput{WordID: 1, State: "review", DueAt: t2, IntervalDays: 4, Ease: 2.7, Repetitions: 2, Lapses: 0}
	if accepted, err = st.SyncProgress(ctx, user.ID, []model.ProgressInput{updated}, t2); err != nil || accepted != 1 {
		t.Fatalf("SyncProgress update accepted=%d err=%v", accepted, err)
	}
	if all, _, _ := st.ListProgress(ctx, user.ID, nil, nil, 50); len(all) != 3 {
		t.Fatalf("upsert changed row count to %d, want 3", len(all))
	}
	got, err := st.GetProgress(ctx, user.ID, 1)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if got.State != "review" || got.Ease != 2.7 || got.IntervalDays != 4 || got.UpdatedAt != t2 || got.LastReviewedAt != nil {
		t.Fatalf("unexpected updated progress: %+v", got)
	}
	if _, err := st.GetProgress(ctx, user.ID, 999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetProgress(unknown) error = %v, want ErrNotFound", err)
	}

	// since t1 only returns the row updated at t2.
	since := t1
	recent, _, err := st.ListProgress(ctx, user.ID, &since, nil, 50)
	if err != nil || len(recent) != 1 || recent[0].WordID != 1 {
		t.Fatalf("ListProgress since = %+v, %v", recent, err)
	}

	// Cursor pagination: order is (t1,2), (t1,3), (t2,1).
	page1, more, err := st.ListProgress(ctx, user.ID, nil, nil, 2)
	if err != nil || len(page1) != 2 || !more || page1[0].WordID != 2 || page1[1].WordID != 3 {
		t.Fatalf("page1 = %+v, more=%v, err=%v", page1, more, err)
	}
	lastItem := page1[len(page1)-1]
	page2, more, err := st.ListProgress(ctx, user.ID, nil, &store.Cursor{UpdatedAt: lastItem.UpdatedAt, ID: lastItem.WordID}, 2)
	if err != nil || len(page2) != 1 || more || page2[0].WordID != 1 {
		t.Fatalf("page2 = %+v, more=%v, err=%v", page2, more, err)
	}

	// Counts: word 1 and 2 are non-mastered and due by t2; word 3 is mastered.
	counts, err := st.CountProgress(ctx, user.ID, t2)
	if err != nil {
		t.Fatalf("CountProgress: %v", err)
	}
	if counts.Total != 3 || counts.Mastered != 1 || counts.Due != 2 {
		t.Fatalf("CountProgress = %+v, want total=3 mastered=1 due=2", counts)
	}
	counts, err = st.CountProgress(ctx, user.ID, "2025-12-31T00:00:00Z")
	if err != nil || counts.Due != 0 {
		t.Fatalf("CountProgress(before due) = %+v, %v", counts, err)
	}
	if otherList, _, err := st.ListProgress(ctx, other.ID, nil, nil, 50); err != nil || len(otherList) != 0 {
		t.Fatalf("other user progress = %v, %v", otherList, err)
	}
}

func TestCheckinsUpsertAndList(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	user := mustUser(t, st, "alice")

	if err := st.UpsertCheckin(ctx, user.ID, model.CheckinInput{Date: "2026-12-22", LearnedCount: 10, ReviewedCount: 15, CorrectCount: 22, WrongCount: 3, DurationSec: 600}, t1); err != nil {
		t.Fatalf("UpsertCheckin: %v", err)
	}
	if err := st.UpsertCheckin(ctx, user.ID, model.CheckinInput{Date: "2026-12-22", LearnedCount: 5, ReviewedCount: 5, CorrectCount: 8, WrongCount: 2, DurationSec: 300}, t2); err != nil {
		t.Fatalf("UpsertCheckin update: %v", err)
	}
	if err := st.UpsertCheckin(ctx, user.ID, model.CheckinInput{Date: "2026-12-21", LearnedCount: 1, ReviewedCount: 2, CorrectCount: 3, WrongCount: 0, DurationSec: 60}, t1); err != nil {
		t.Fatalf("UpsertCheckin second date: %v", err)
	}

	items, err := st.ListCheckins(ctx, user.ID, nil, nil)
	if err != nil || len(items) != 2 {
		t.Fatalf("ListCheckins = %d items, %v", len(items), err)
	}
	if items[0].Date != "2026-12-21" || items[1].Date != "2026-12-22" {
		t.Fatalf("checkins not ordered by date: %+v", items)
	}
	if items[1].LearnedCount != 5 || items[1].ReviewedCount != 5 || items[1].DurationSec != 300 {
		t.Fatalf("same-day checkin was not updated: %+v", items[1])
	}

	var createdAt, updatedAt string
	if err := st.DB().QueryRowContext(ctx, `SELECT created_at, updated_at FROM checkins WHERE user_id = ? AND date = '2026-12-22'`, user.ID).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatalf("select checkin timestamps: %v", err)
	}
	if createdAt != t1 || updatedAt != t2 {
		t.Fatalf("checkin timestamps created=%s updated=%s, want %s/%s", createdAt, updatedAt, t1, t2)
	}

	from, to := "2026-12-22", "2026-12-22"
	bounded, err := st.ListCheckins(ctx, user.ID, &from, &to)
	if err != nil || len(bounded) != 1 || bounded[0].Date != "2026-12-22" {
		t.Fatalf("bounded ListCheckins = %+v, %v", bounded, err)
	}

	dates, err := st.CheckinDates(ctx, user.ID)
	if err != nil || len(dates) != 2 || dates[0] != "2026-12-21" || dates[1] != "2026-12-22" {
		t.Fatalf("CheckinDates = %v, %v", dates, err)
	}

	got, err := st.GetCheckin(ctx, user.ID, "2026-12-22")
	if err != nil || got.LearnedCount != 5 {
		t.Fatalf("GetCheckin = %+v, %v", got, err)
	}
	if _, err := st.GetCheckin(ctx, user.ID, "2099-01-01"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetCheckin(missing) error = %v, want ErrNotFound", err)
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migrate-test.db")
	first, err := store.Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first: %v", err)
	}
	second, err := store.Open(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer func() { _ = second.Close() }()
	var n int
	if err := second.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatalf("select schema_migrations: %v", err)
	}
	if n != 6 {
		t.Fatalf("schema_migrations rows = %d, want 6", n)
	}
	for _, table := range []string{"passages", "sentences", "sentence_words", "app_settings", "word_translations",
		"knowledge_imports", "knowledge_sentences", "knowledge_words"} {
		var name string
		if err := second.DB().QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name); err != nil {
			t.Errorf("table %s missing after migration: %v", table, err)
		}
	}
	// Columns added in v0.3.0 must exist after migration.
	columns := map[string][]string{
		"users":          {"role", "status"},
		"words":          {"source", "deleted"},
		"grammar_points": {"source", "deleted"},
		"sentences":      {"text_hash"},
		"word_progress":  {"snoozed_until"},
		"wordbook":       {"snoozed_until"},
		"word_packs":     {"visible"},
	}
	for table, want := range columns {
		rows, err := second.DB().Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			t.Fatalf("table_info(%s): %v", table, err)
		}
		have := map[string]bool{}
		for rows.Next() {
			var (
				cid     int
				name    string
				ctype   string
				notnull int
				dflt    sql.NullString
				pk      int
			)
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
				rows.Close()
				t.Fatalf("scan table_info(%s): %v", table, err)
			}
			have[name] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("iterate table_info(%s): %v", table, err)
		}
		rows.Close()
		for _, col := range want {
			if !have[col] {
				t.Errorf("column %s.%s missing after migration", table, col)
			}
		}
	}
	// The text_hash index must exist as well.
	var indexName string
	if err := second.DB().QueryRow(`SELECT name FROM sqlite_master WHERE type = 'index' AND name = 'idx_sentences_user_text_hash'`).Scan(&indexName); err != nil {
		t.Errorf("idx_sentences_user_text_hash missing after migration: %v", err)
	}
}
