package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

func TestUserRoleStatusAndAdminQueries(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	admin, err := st.CreateUserWithOptions(ctx, store.NewUser{
		Username: "root", PasswordHash: "hash", DisplayName: "Root",
		Role: model.RoleAdmin, Status: model.StatusActive,
	})
	if err != nil {
		t.Fatalf("CreateUserWithOptions admin: %v", err)
	}
	if admin.Role != model.RoleAdmin || admin.Status != model.StatusActive || admin.DailyGoal != model.DefaultDailyGoal {
		t.Fatalf("unexpected admin: %+v", admin)
	}
	alice, err := st.CreateUserWithOptions(ctx, store.NewUser{
		Username: "alice", PasswordHash: "hash", DisplayName: "Alice W", Status: model.StatusPending,
	})
	if err != nil {
		t.Fatalf("CreateUserWithOptions alice: %v", err)
	}
	if alice.Role != model.RoleUser || alice.Status != model.StatusPending {
		t.Fatalf("unexpected alice: %+v", alice)
	}
	bob, err := st.CreateUserWithOptions(ctx, store.NewUser{
		Username: "bob", PasswordHash: "hash", Status: model.StatusDisabled, DailyGoal: 35,
	})
	if err != nil {
		t.Fatalf("CreateUserWithOptions bob: %v", err)
	}
	if bob.DisplayName != "bob" || bob.Role != model.RoleUser || bob.Status != model.StatusDisabled || bob.DailyGoal != 35 {
		t.Fatalf("unexpected bob: %+v", bob)
	}
	if _, err := st.CreateUserWithOptions(ctx, store.NewUser{Username: "alice", PasswordHash: "hash"}); !errors.Is(err, store.ErrUsernameTaken) {
		t.Fatalf("duplicate username error = %v, want ErrUsernameTaken", err)
	}

	counts, err := st.UserCounts(ctx)
	if err != nil {
		t.Fatalf("UserCounts: %v", err)
	}
	if counts.Total != 3 || counts.Active != 1 || counts.Pending != 1 || counts.Disabled != 1 || counts.Admins != 1 {
		t.Fatalf("UserCounts = %+v", counts)
	}
	if n, err := st.CountActiveAdmins(ctx); err != nil || n != 1 {
		t.Fatalf("CountActiveAdmins = %d, %v, want 1", n, err)
	}
	if n, err := st.CountAdmins(ctx); err != nil || n != 1 {
		t.Fatalf("CountAdmins = %d, %v, want 1", n, err)
	}

	// UpdateUserAdmin applies every provided field.
	name := "Alice Updated"
	role := model.RoleAdmin
	status := model.StatusActive
	goal := 42
	hash := "new-hash"
	updated, err := st.UpdateUserAdmin(ctx, alice.ID, store.UserUpdate{
		DisplayName: &name, Role: &role, Status: &status, DailyGoal: &goal, PasswordHash: &hash,
	})
	if err != nil {
		t.Fatalf("UpdateUserAdmin: %v", err)
	}
	if updated.DisplayName != name || updated.Role != role || updated.Status != status || updated.DailyGoal != 42 || updated.PasswordHash != "new-hash" {
		t.Fatalf("unexpected update: %+v", updated)
	}
	// The self-service UpdateUser path must not touch role or status.
	selfName := "Alice Self"
	selfUpdated, err := st.UpdateUser(ctx, alice.ID, &selfName, nil)
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if selfUpdated.Role != model.RoleAdmin || selfUpdated.Status != model.StatusActive || selfUpdated.DisplayName != "Alice Self" {
		t.Fatalf("UpdateUser changed role/status: %+v", selfUpdated)
	}
	if _, err := st.UpdateUserAdmin(ctx, 9999, store.UserUpdate{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateUserAdmin(unknown) error = %v, want ErrNotFound", err)
	}

	// Data for the per-user stats.
	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{{ClientID: "c1", Word: "apple", Source: "extension"}}, t1); err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
	rec := passageRec("sentence", "", "", "", 1, 2, 0)
	if _, _, _, err := st.CreatePassage(ctx, alice.ID, "p1", rec,
		[]store.PassageSentenceInput{{Position: 1, Text: "Hello world.", Words: []string{"hello", "world"}, MatchedWordIDs: []int64{}}}, nil, t1); err != nil {
		t.Fatalf("CreatePassage: %v", err)
	}
	if err := st.UpsertCheckin(ctx, alice.ID, model.CheckinInput{Date: "2026-12-22", LearnedCount: 5}, t1); err != nil {
		t.Fatalf("UpsertCheckin: %v", err)
	}

	au, err := st.AdminUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatalf("AdminUserByID: %v", err)
	}
	if au.Username != "alice" || au.DisplayName != "Alice Self" || au.Role != model.RoleAdmin || au.Status != model.StatusActive || au.DailyGoal != 42 {
		t.Fatalf("unexpected AdminUserByID: %+v", au)
	}
	if au.Stats.Wordbook != 1 || au.Stats.Passages != 1 || au.Stats.Checkins != 1 {
		t.Fatalf("unexpected stats: %+v", au.Stats)
	}
	if _, err := st.AdminUserByID(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("AdminUserByID(unknown) error = %v, want ErrNotFound", err)
	}
	stats, err := st.UserStats(ctx, bob.ID)
	if err != nil || stats.Wordbook != 0 || stats.Passages != 0 || stats.Checkins != 0 {
		t.Fatalf("UserStats(bob) = %+v, %v", stats, err)
	}

	// Listing: id order, stats, filters and cursor pagination.
	all, more, err := st.ListAdminUsers(ctx, "", "", 0, 10)
	if err != nil || more || len(all) != 3 {
		t.Fatalf("ListAdminUsers = %d items, more=%v, err=%v", len(all), more, err)
	}
	if all[0].ID != admin.ID || all[1].ID != alice.ID || all[2].ID != bob.ID {
		t.Fatalf("users not ordered by id: %+v", all)
	}
	if all[1].Stats.Wordbook != 1 || all[1].Stats.Passages != 1 || all[1].Stats.Checkins != 1 {
		t.Fatalf("list stats for alice = %+v", all[1].Stats)
	}
	disabled, _, err := st.ListAdminUsers(ctx, model.StatusDisabled, "", 0, 10)
	if err != nil || len(disabled) != 1 || disabled[0].ID != bob.ID {
		t.Fatalf("status filter = %+v, %v", disabled, err)
	}
	pending, _, err := st.ListAdminUsers(ctx, model.StatusPending, "", 0, 10)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending filter = %+v, %v", pending, err)
	}
	byName, _, err := st.ListAdminUsers(ctx, "", "ali", 0, 10)
	if err != nil || len(byName) != 1 || byName[0].ID != alice.ID {
		t.Fatalf("q=ali = %+v, %v", byName, err)
	}
	byDisplay, _, err := st.ListAdminUsers(ctx, "", "SELF", 0, 10)
	if err != nil || len(byDisplay) != 1 || byDisplay[0].ID != alice.ID {
		t.Fatalf("q=SELF (display name, case-insensitive) = %+v, %v", byDisplay, err)
	}
	wild, _, err := st.ListAdminUsers(ctx, "", "%", 0, 10)
	if err != nil || len(wild) != 0 {
		t.Fatalf("q=%% should be escaped and match nothing: %+v, %v", wild, err)
	}
	page1, more, err := st.ListAdminUsers(ctx, "", "", 0, 2)
	if err != nil || len(page1) != 2 || !more {
		t.Fatalf("page1 = %d items, more=%v, err=%v", len(page1), more, err)
	}
	page2, more, err := st.ListAdminUsers(ctx, "", "", page1[len(page1)-1].ID, 2)
	if err != nil || len(page2) != 1 || more || page2[0].ID != bob.ID {
		t.Fatalf("page2 = %+v, more=%v, err=%v", page2, more, err)
	}
}

func TestDeleteUserCascade(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")

	// Bob has data in every per-user table.
	if _, _, _, err := st.SyncWordbook(ctx, bob.ID, []model.WordbookInput{{ClientID: "b1", Word: "apple", Source: "extension"}}, t1); err != nil {
		t.Fatalf("SyncWordbook(bob): %v", err)
	}
	rec := passageRec("sentence", "", "", "", 1, 2, 0)
	if _, _, _, err := st.CreatePassage(ctx, bob.ID, "b-passage", rec,
		[]store.PassageSentenceInput{{Position: 1, Text: "Hello world.", Words: []string{"hello", "world"}, MatchedWordIDs: []int64{}}}, nil, t1); err != nil {
		t.Fatalf("CreatePassage(bob): %v", err)
	}
	if _, err := st.SyncProgress(ctx, bob.ID, []model.ProgressInput{{WordID: 1, State: "learning", DueAt: t1, Ease: 2.5}}, t1); err != nil {
		t.Fatalf("SyncProgress(bob): %v", err)
	}
	if err := st.UpsertCheckin(ctx, bob.ID, model.CheckinInput{Date: "2026-12-22", LearnedCount: 3}, t1); err != nil {
		t.Fatalf("UpsertCheckin(bob): %v", err)
	}
	// Alice's data must survive.
	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{{ClientID: "a1", Word: "banana", Source: "extension"}}, t1); err != nil {
		t.Fatalf("SyncWordbook(alice): %v", err)
	}
	if err := st.UpsertCheckin(ctx, alice.ID, model.CheckinInput{Date: "2026-12-22", LearnedCount: 1}, t1); err != nil {
		t.Fatalf("UpsertCheckin(alice): %v", err)
	}

	if err := st.DeleteUser(ctx, bob.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := st.GetUserByID(ctx, bob.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted user still exists: %v", err)
	}
	if items, _, err := st.ListWordbook(ctx, bob.ID, "", nil, nil, 50); err != nil || len(items) != 0 {
		t.Fatalf("bob wordbook = %v, %v", items, err)
	}
	if list, _, err := st.ListPassages(ctx, bob.ID, "", nil, 10); err != nil || len(list) != 0 {
		t.Fatalf("bob passages = %v, %v", list, err)
	}
	if list, _, err := st.ListProgress(ctx, bob.ID, nil, nil, 50); err != nil || len(list) != 0 {
		t.Fatalf("bob progress = %v, %v", list, err)
	}
	if list, err := st.ListCheckins(ctx, bob.ID, nil, nil); err != nil || len(list) != 0 {
		t.Fatalf("bob checkins = %v, %v", list, err)
	}
	rawQueries := []string{
		`SELECT COUNT(*) FROM sentence_words WHERE user_id = ?`,
		`SELECT COUNT(*) FROM sentences WHERE user_id = ?`,
		`SELECT COUNT(*) FROM passages WHERE user_id = ?`,
		`SELECT COUNT(*) FROM wordbook WHERE user_id = ?`,
		`SELECT COUNT(*) FROM word_progress WHERE user_id = ?`,
		`SELECT COUNT(*) FROM checkins WHERE user_id = ?`,
	}
	for _, q := range rawQueries {
		var n int
		if err := st.DB().QueryRowContext(ctx, q, bob.ID).Scan(&n); err != nil {
			t.Fatalf("query %q: %v", q, err)
		}
		if n != 0 {
			t.Errorf("%s = %d, want 0", q, n)
		}
	}

	// Alice's data is untouched.
	if _, err := st.GetUserByID(ctx, alice.ID); err != nil {
		t.Fatalf("alice was affected: %v", err)
	}
	if items, _, err := st.ListWordbook(ctx, alice.ID, "", nil, nil, 50); err != nil || len(items) != 1 {
		t.Fatalf("alice wordbook = %v, %v", items, err)
	}
	if list, err := st.ListCheckins(ctx, alice.ID, nil, nil); err != nil || len(list) != 1 {
		t.Fatalf("alice checkins = %v, %v", list, err)
	}
	if err := st.DeleteUser(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteUser(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestAdminWordCRUDAndSoftDelete(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	user := mustUser(t, st, "alice")

	for _, p := range []model.WordPack{
		{Code: "primary", Name: "小学核心词", Description: "d1", Level: "primary", SortOrder: 1, Version: "v1", UpdatedAt: t1},
		{Code: "cet4", Name: "四级", Description: "d2", Level: "cet4", SortOrder: 2, Version: "v1", UpdatedAt: t1},
	} {
		if err := st.UpsertPack(ctx, p); err != nil {
			t.Fatalf("UpsertPack: %v", err)
		}
	}
	seedApple := sampleWord("primary", "apple", t1, 1)
	seedApple.Definitions[0].Meaning = "苹果"
	if err := st.UpsertWord(ctx, seedApple); err != nil {
		t.Fatalf("UpsertWord: %v", err)
	}
	appleID := mustWordID(t, st, "primary", "apple")

	// Create an admin word.
	zebra := model.Word{
		PackCode: "primary", Headword: "zebra", PhoneticUk: "/z/", PhoneticUs: "/z/", PartOfSpeech: "n.",
		Definitions: []model.Definition{{Pos: "n.", Meaning: "斑马"}},
		Phrases:     []model.Phrase{}, Tags: []string{"admin"}, Difficulty: 2,
	}
	created, err := st.CreateAdminWord(ctx, zebra, "v9", t2)
	if err != nil {
		t.Fatalf("CreateAdminWord: %v", err)
	}
	if created.ID <= 0 || created.Source != model.SourceAdmin || created.Deleted || created.Version != "v9" ||
		created.UpdatedAt != t2 {
		t.Fatalf("unexpected created word: %+v", created)
	}
	if _, err := st.CreateAdminWord(ctx, zebra, "v9", t2); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate CreateAdminWord error = %v, want ErrConflict", err)
	}
	lion := model.Word{
		PackCode: "primary", Headword: "lion", PartOfSpeech: "n.",
		Definitions: []model.Definition{{Pos: "n.", Meaning: "狮子"}},
		Phrases:     []model.Phrase{}, Tags: []string{}, Difficulty: 1,
	}
	lionCreated, err := st.CreateAdminWord(ctx, lion, "v9", t2)
	if err != nil {
		t.Fatalf("CreateAdminWord(lion): %v", err)
	}

	// Update an admin word.
	zebraV2 := zebra
	zebraV2.Definitions = []model.Definition{{Pos: "n.", Meaning: "斑马（更新）"}}
	zebraV2.Difficulty = 3
	updated, err := st.UpdateAdminWord(ctx, created.ID, zebraV2, "v10", t3)
	if err != nil {
		t.Fatalf("UpdateAdminWord: %v", err)
	}
	if updated.Definitions[0].Meaning != "斑马（更新）" || updated.Difficulty != 3 || updated.Version != "v10" ||
		updated.UpdatedAt != t3 || updated.Source != model.SourceAdmin || updated.ID != created.ID {
		t.Fatalf("unexpected updated word: %+v", updated)
	}
	// created_at is preserved by an update (AdminWord does not expose it).
	var createdAt string
	if err := st.DB().QueryRowContext(ctx, `SELECT created_at FROM words WHERE id = ?`, created.ID).Scan(&createdAt); err != nil {
		t.Fatalf("select created_at: %v", err)
	}
	if createdAt != t2 {
		t.Fatalf("created_at = %q, want %q (preserved on update)", createdAt, t2)
	}
	// Renaming into an existing key conflicts.
	rename := zebraV2
	rename.Headword = "lion"
	if _, err := st.UpdateAdminWord(ctx, created.ID, rename, "v10", t3); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("rename conflict error = %v, want ErrConflict", err)
	}
	if _, err := st.UpdateAdminWord(ctx, 999999, zebraV2, "v10", t3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateAdminWord(unknown) error = %v, want ErrNotFound", err)
	}

	// Editing a seed row through the admin path marks it as admin-managed.
	seedEdit := sampleWord("primary", "apple", t3, 2)
	seedEdit.Definitions[0].Meaning = "苹果（后台改）"
	editedApple, err := st.UpdateAdminWord(ctx, appleID, seedEdit, "v10", t3)
	if err != nil {
		t.Fatalf("UpdateAdminWord(seed): %v", err)
	}
	if editedApple.Source != model.SourceAdmin || editedApple.Definitions[0].Meaning != "苹果（后台改）" {
		t.Fatalf("seed row not marked admin: %+v", editedApple)
	}

	// Admin packs report visible word counts and sort order.
	packs, err := st.ListAdminPacks(ctx)
	if err != nil || len(packs) != 2 {
		t.Fatalf("ListAdminPacks = %+v, %v", packs, err)
	}
	if packs[0].Code != "primary" || packs[0].SortOrder != 1 || packs[0].WordCount != 3 {
		t.Fatalf("unexpected primary pack: %+v", packs[0])
	}
	if packs[1].Code != "cet4" || packs[1].SortOrder != 2 || packs[1].WordCount != 0 {
		t.Fatalf("unexpected cet4 pack: %+v", packs[1])
	}

	// Admin word list: ordering, source, filters and pagination.
	all, more, err := st.ListAdminWords(ctx, "primary", "", 0, 10)
	if err != nil || more || len(all) != 3 {
		t.Fatalf("ListAdminWords = %d items, more=%v, err=%v", len(all), more, err)
	}
	if all[0].ID != appleID || all[0].Source != model.SourceAdmin || all[1].ID != created.ID || all[2].ID != lionCreated.ID {
		t.Fatalf("unexpected admin words: %+v", all)
	}
	byQ, _, err := st.ListAdminWords(ctx, "primary", "ZEB", 0, 10)
	if err != nil || len(byQ) != 1 || byQ[0].ID != created.ID {
		t.Fatalf("q=ZEB = %+v, %v", byQ, err)
	}
	if wild, _, err := st.ListAdminWords(ctx, "", "%", 0, 10); err != nil || len(wild) != 0 {
		t.Fatalf("q=%% should be escaped: %+v, %v", wild, err)
	}
	if otherPack, _, err := st.ListAdminWords(ctx, "cet4", "", 0, 10); err != nil || len(otherPack) != 0 {
		t.Fatalf("pack filter = %+v, %v", otherPack, err)
	}
	page1, more, err := st.ListAdminWords(ctx, "primary", "", 0, 2)
	if err != nil || len(page1) != 2 || !more {
		t.Fatalf("admin words page1 = %d, more=%v, err=%v", len(page1), more, err)
	}
	page2, more, err := st.ListAdminWords(ctx, "primary", "", page1[len(page1)-1].ID, 2)
	if err != nil || len(page2) != 1 || more || page2[0].ID != lionCreated.ID {
		t.Fatalf("admin words page2 = %+v, more=%v, err=%v", page2, more, err)
	}

	// Soft delete: hidden from public and admin lists, progress removed.
	if _, err := st.SyncProgress(ctx, user.ID, []model.ProgressInput{{WordID: created.ID, State: "learning", DueAt: t1, Ease: 2.5}}, t1); err != nil {
		t.Fatalf("SyncProgress: %v", err)
	}
	if err := st.DeleteAdminWord(ctx, created.ID, t3); err != nil {
		t.Fatalf("DeleteAdminWord: %v", err)
	}
	if _, err := st.GetWord(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("soft-deleted word still public: %v", err)
	}
	hidden, err := st.GetAdminWord(ctx, created.ID)
	if err != nil || !hidden.Deleted || hidden.Source != model.SourceAdmin {
		t.Fatalf("GetAdminWord after delete = %+v, %v", hidden, err)
	}
	visible, _, err := st.ListWords(ctx, "primary", nil, 0, 10)
	if err != nil || len(visible) != 2 {
		t.Fatalf("ListWords after delete = %d, err=%v", len(visible), err)
	}
	for _, w := range visible {
		if w.ID == created.ID {
			t.Fatalf("soft-deleted word leaked into ListWords")
		}
	}
	if matches, err := st.LookupWords(ctx, []string{"zebra"}); err != nil || len(matches) != 0 {
		t.Fatalf("LookupWords returned a soft-deleted word: %+v, %v", matches, err)
	}
	if _, err := st.GetProgress(ctx, user.ID, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("word_progress for the deleted word still exists: %v", err)
	}
	packs, _ = st.ListAdminPacks(ctx)
	if packs[0].WordCount != 2 {
		t.Fatalf("pack wordCount after delete = %d, want 2", packs[0].WordCount)
	}
	if n, err := st.CountWords(ctx); err != nil || n != 2 {
		t.Fatalf("CountWords = %d, %v, want 2", n, err)
	}
	// The raw row still exists (soft delete).
	if _, err := st.WordsByPack(ctx, "primary"); err != nil {
		t.Fatalf("WordsByPack: %v", err)
	}
	if byHeadword, _ := st.WordsByPack(ctx, "primary"); len(byHeadword) != 3 || !byHeadword["zebra"].Deleted {
		t.Fatalf("soft-deleted row missing from WordsByPack: %+v", byHeadword)
	}

	// Creating the same key again restores the soft-deleted row.
	restored, err := st.CreateAdminWord(ctx, zebra, "v11", t3)
	if err != nil {
		t.Fatalf("CreateAdminWord restore: %v", err)
	}
	if restored.ID != created.ID || restored.Deleted || restored.Source != model.SourceAdmin || restored.Version != "v11" ||
		restored.Definitions[0].Meaning != "斑马" {
		t.Fatalf("unexpected restored word: %+v", restored)
	}
	// Delete again and restore through UpdateAdminWord.
	if err := st.DeleteAdminWord(ctx, created.ID, t3); err != nil {
		t.Fatalf("DeleteAdminWord second: %v", err)
	}
	restored2, err := st.UpdateAdminWord(ctx, created.ID, zebraV2, "v12", t3)
	if err != nil {
		t.Fatalf("UpdateAdminWord restore: %v", err)
	}
	if restored2.Deleted || restored2.Version != "v12" || restored2.Definitions[0].Meaning != "斑马（更新）" {
		t.Fatalf("unexpected update-restored word: %+v", restored2)
	}
	if err := st.DeleteAdminWord(ctx, 999999, t3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteAdminWord(unknown) error = %v, want ErrNotFound", err)
	}

	// Seed upserts never overwrite admin rows and never restore deleted seed rows.
	seedOverwrite := sampleWord("primary", "apple", t3, 1)
	seedOverwrite.Definitions[0].Meaning = "种子覆盖"
	if err := st.UpsertWord(ctx, seedOverwrite); err != nil {
		t.Fatalf("UpsertWord(admin row): %v", err)
	}
	appleNow, err := st.GetAdminWord(ctx, appleID)
	if err != nil {
		t.Fatalf("GetAdminWord(apple): %v", err)
	}
	if appleNow.Definitions[0].Meaning != "苹果（后台改）" || appleNow.Source != model.SourceAdmin {
		t.Fatalf("seed overwrote an admin row: %+v", appleNow)
	}
	pear := sampleWord("primary", "pear", t1, 1)
	if err := st.UpsertWord(ctx, pear); err != nil {
		t.Fatalf("UpsertWord(pear): %v", err)
	}
	pearID := mustWordID(t, st, "primary", "pear")
	if err := st.DeleteAdminWord(ctx, pearID, t3); err != nil {
		t.Fatalf("DeleteAdminWord(pear): %v", err)
	}
	if err := st.UpsertWord(ctx, sampleWord("primary", "pear", t3, 2)); err != nil {
		t.Fatalf("UpsertWord(deleted seed row): %v", err)
	}
	if _, err := st.GetWord(ctx, pearID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted seed row was restored by UpsertWord: %v", err)
	}
	pearNow, err := st.GetAdminWord(ctx, pearID)
	if err != nil || !pearNow.Deleted || pearNow.Source != model.SourceSeed {
		t.Fatalf("deleted seed row state: %+v, %v", pearNow, err)
	}
	// A brand new seed row is written with source=seed.
	if err := st.UpsertWord(ctx, sampleWord("primary", "kiwi", t2, 1)); err != nil {
		t.Fatalf("UpsertWord(kiwi): %v", err)
	}
	kiwiID := mustWordID(t, st, "primary", "kiwi")
	kiwi, err := st.GetAdminWord(ctx, kiwiID)
	if err != nil || kiwi.Source != model.SourceSeed || kiwi.Deleted {
		t.Fatalf("new seed row: %+v, %v", kiwi, err)
	}
}

// mustWordID resolves a (pack, headword) pair to its row id, including
// soft-deleted rows.
func mustWordID(t *testing.T, st *store.Store, pack, headword string) int64 {
	t.Helper()
	words, err := st.WordsByPack(context.Background(), pack)
	if err != nil {
		t.Fatalf("WordsByPack(%s): %v", pack, err)
	}
	w, ok := words[headword]
	if !ok {
		t.Fatalf("word %s/%s not found", pack, headword)
	}
	return w.ID
}

func TestAdminGrammarCRUDAndSoftDelete(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	seedGrammar := model.GrammarPoint{
		Level: "primary", Title: "种子语法", Summary: "种子摘要",
		Sections: []model.GrammarSection{{Heading: "用法", Body: "种子用法"}},
		Examples: []model.GrammarExample{{En: "Seed.", Zh: "种子。"}},
		Tips:     []string{"种子提示"}, SortOrder: 1, Version: "v1", UpdatedAt: t1,
	}
	if err := st.UpsertGrammarPoint(ctx, seedGrammar); err != nil {
		t.Fatalf("UpsertGrammarPoint: %v", err)
	}

	point := model.GrammarPoint{
		Level: "primary", Title: "测试语法", Summary: "测试摘要",
		Sections: []model.GrammarSection{{Heading: "基本用法", Body: "这是用法说明。"}},
		Examples: []model.GrammarExample{{En: "This is a test.", Zh: "这是一个测试。"}},
		Tips:     []string{"提示一"},
	}
	created, err := st.CreateAdminGrammar(ctx, point, "v9", t2)
	if err != nil {
		t.Fatalf("CreateAdminGrammar: %v", err)
	}
	if created.ID <= 0 || created.Source != model.SourceAdmin || created.Deleted || created.Version != "v9" ||
		created.UpdatedAt != t2 || created.SortOrder != 2 {
		t.Fatalf("unexpected created grammar: %+v", created)
	}
	if _, err := st.CreateAdminGrammar(ctx, point, "v9", t2); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate CreateAdminGrammar error = %v, want ErrConflict", err)
	}

	// Update.
	pointV2 := point
	pointV2.Title = "测试语法2"
	pointV2.Summary = "更新摘要"
	pointV2.Sections = []model.GrammarSection{{Heading: "新用法", Body: "新说明"}}
	updated, err := st.UpdateAdminGrammar(ctx, created.ID, pointV2, "v10", t3)
	if err != nil {
		t.Fatalf("UpdateAdminGrammar: %v", err)
	}
	if updated.Title != "测试语法2" || updated.Summary != "更新摘要" || updated.Version != "v10" ||
		updated.UpdatedAt != t3 || updated.Source != model.SourceAdmin || updated.Sections[0].Heading != "新用法" {
		t.Fatalf("unexpected updated grammar: %+v", updated)
	}
	// Renaming into an existing (level, title) conflicts.
	rename := pointV2
	rename.Title = "种子语法"
	if _, err := st.UpdateAdminGrammar(ctx, created.ID, rename, "v10", t3); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("grammar rename conflict error = %v, want ErrConflict", err)
	}
	if _, err := st.UpdateAdminGrammar(ctx, 999999, pointV2, "v10", t3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateAdminGrammar(unknown) error = %v, want ErrNotFound", err)
	}

	// Admin list includes the source column and filters.
	list, more, err := st.ListAdminGrammar(ctx, "primary", "", 0, 10)
	if err != nil || more || len(list) != 2 {
		t.Fatalf("ListAdminGrammar = %d items, more=%v, err=%v", len(list), more, err)
	}
	if list[0].Title != "种子语法" || list[0].Source != model.SourceSeed || list[1].ID != created.ID || list[1].Source != model.SourceAdmin {
		t.Fatalf("unexpected admin grammar list: %+v", list)
	}
	byQ, _, err := st.ListAdminGrammar(ctx, "primary", "更新", 0, 10)
	if err != nil || len(byQ) != 1 || byQ[0].ID != created.ID {
		t.Fatalf("q=更新 = %+v, %v", byQ, err)
	}
	if otherLevel, _, err := st.ListAdminGrammar(ctx, "cet4", "", 0, 10); err != nil || len(otherLevel) != 0 {
		t.Fatalf("level filter = %+v, %v", otherLevel, err)
	}
	page1, more, err := st.ListAdminGrammar(ctx, "", "", 0, 1)
	if err != nil || len(page1) != 1 || !more {
		t.Fatalf("grammar page1 = %d, more=%v, err=%v", len(page1), more, err)
	}
	page2, more, err := st.ListAdminGrammar(ctx, "", "", page1[0].ID, 1)
	if err != nil || len(page2) != 1 || more || page2[0].ID != created.ID {
		t.Fatalf("grammar page2 = %+v, more=%v, err=%v", page2, more, err)
	}

	// Soft delete hides it from public queries.
	if err := st.DeleteAdminGrammar(ctx, created.ID, t3); err != nil {
		t.Fatalf("DeleteAdminGrammar: %v", err)
	}
	if _, err := st.GetGrammar(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("soft-deleted grammar still public: %v", err)
	}
	hidden, err := st.GetAdminGrammar(ctx, created.ID)
	if err != nil || !hidden.Deleted || hidden.Source != model.SourceAdmin {
		t.Fatalf("GetAdminGrammar after delete = %+v, %v", hidden, err)
	}
	if n, err := st.CountGrammar(ctx); err != nil || n != 1 {
		t.Fatalf("CountGrammar = %d, %v, want 1", n, err)
	}
	if public, _, err := st.ListGrammar(ctx, "primary", nil, 0, 10); err != nil || len(public) != 1 {
		t.Fatalf("ListGrammar after delete = %+v, %v", public, err)
	}
	if err := st.DeleteAdminGrammar(ctx, 999999, t3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteAdminGrammar(unknown) error = %v, want ErrNotFound", err)
	}
	// Creating the same key again restores the row. The update above renamed
	// the row to "测试语法2", so the restore has to use that title.
	restorePoint := pointV2
	restorePoint.Summary = "恢复摘要"
	restored, err := st.CreateAdminGrammar(ctx, restorePoint, "v11", t3)
	if err != nil {
		t.Fatalf("CreateAdminGrammar restore: %v", err)
	}
	if restored.ID != created.ID || restored.Deleted || restored.Title != "测试语法2" || restored.Summary != "恢复摘要" ||
		restored.Version != "v11" || restored.Source != model.SourceAdmin || restored.SortOrder != created.SortOrder {
		t.Fatalf("unexpected restored grammar: %+v", restored)
	}

	// Seed upserts never overwrite admin rows. The restored row is admin-managed
	// and keyed by (primary, 测试语法2).
	seedOverwrite := seedGrammar
	seedOverwrite.Title = "测试语法2"
	seedOverwrite.Summary = "种子覆盖"
	seedOverwrite.UpdatedAt = t3
	if err := st.UpsertGrammarPoint(ctx, seedOverwrite); err != nil {
		t.Fatalf("UpsertGrammarPoint(admin row): %v", err)
	}
	seedNow, err := st.GetAdminGrammar(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetAdminGrammar(admin row): %v", err)
	}
	if seedNow.Summary != "恢复摘要" || seedNow.Source != model.SourceAdmin || seedNow.Deleted {
		t.Fatalf("seed overwrote an admin row: %+v", seedNow)
	}
	// Seed upserts never restore deleted seed rows.
	if err := st.DeleteAdminGrammar(ctx, list[0].ID, t3); err != nil {
		t.Fatalf("DeleteAdminGrammar(seed): %v", err)
	}
	if err := st.UpsertGrammarPoint(ctx, seedGrammar); err != nil {
		t.Fatalf("UpsertGrammarPoint(deleted seed row): %v", err)
	}
	if _, err := st.GetGrammar(ctx, list[0].ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted seed grammar was restored by UpsertGrammarPoint: %v", err)
	}
	if got, err := st.GetAdminGrammar(ctx, list[0].ID); err != nil || !got.Deleted || got.Source != model.SourceSeed {
		t.Fatalf("deleted seed grammar state: %+v, %v", got, err)
	}
}

func TestAdminSubmissionsAndOverview(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, st, "alice")
	bob := mustUser(t, st, "bob")

	recSentence := passageRec("sentence", "", "https://example.com/a", "", 1, 2, 0)
	aliceSentenceID, _, _, err := st.CreatePassage(ctx, alice.ID, "a-p1", recSentence,
		[]store.PassageSentenceInput{{Position: 1, Text: "Alice sentence one.", Words: []string{"alice", "sentence"}, MatchedWordIDs: []int64{}}}, nil, t1)
	if err != nil {
		t.Fatalf("CreatePassage(alice sentence): %v", err)
	}
	recArticle := passageRec("article", "Alice article", "https://example.com/b", "", 2, 3, 1)
	aliceArticleID, _, _, err := st.CreatePassage(ctx, alice.ID, "a-p2", recArticle,
		[]store.PassageSentenceInput{
			{Position: 1, Text: "Alice article first.", Words: []string{"alice"}, MatchedWordIDs: []int64{}},
			{Position: 2, Text: "Alice article second.", Words: []string{"article"}, MatchedWordIDs: []int64{}},
		}, nil, t2)
	if err != nil {
		t.Fatalf("CreatePassage(alice article): %v", err)
	}
	bobPassageID, _, _, err := st.CreatePassage(ctx, bob.ID, "b-p1", recSentence,
		[]store.PassageSentenceInput{{Position: 1, Text: "Bob sentence.", Words: []string{"bob"}, MatchedWordIDs: []int64{}}}, nil, t3)
	if err != nil {
		t.Fatalf("CreatePassage(bob): %v", err)
	}
	if _, _, _, err := st.SyncWordbook(ctx, alice.ID, []model.WordbookInput{
		{ClientID: "a-w1", Word: "apple", Translation: "苹果", Source: "extension"},
		{ClientID: "a-w2", Word: "banana", Translation: "香蕉", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook(alice): %v", err)
	}
	if _, _, _, err := st.SyncWordbook(ctx, bob.ID, []model.WordbookInput{
		{ClientID: "b-w1", Word: "cherry", Translation: "樱桃", Source: "extension"},
	}, t1); err != nil {
		t.Fatalf("SyncWordbook(bob): %v", err)
	}
	if err := st.UpsertCheckin(ctx, alice.ID, model.CheckinInput{Date: "2026-12-22", LearnedCount: 5}, t1); err != nil {
		t.Fatalf("UpsertCheckin(alice): %v", err)
	}
	if err := st.UpsertCheckin(ctx, bob.ID, model.CheckinInput{Date: "2026-12-21", LearnedCount: 2}, t1); err != nil {
		t.Fatalf("UpsertCheckin(bob): %v", err)
	}

	// Passages: all users, newest id first.
	all, more, err := st.ListAdminPassages(ctx, 0, "", 0, 10)
	if err != nil || more || len(all) != 3 {
		t.Fatalf("ListAdminPassages = %d items, more=%v, err=%v", len(all), more, err)
	}
	if all[0].ID != bobPassageID || all[0].UserID != bob.ID || all[0].Username != "bob" || all[0].Preview != "Bob sentence." ||
		all[0].Kind != "sentence" || all[0].SentenceCount != 1 || all[0].WordCount != 2 {
		t.Fatalf("unexpected bob passage summary: %+v", all[0])
	}
	if all[1].ID != aliceArticleID || all[1].UserID != alice.ID || all[1].Username != "alice" || all[1].Title != "Alice article" ||
		all[1].SourceURL != "https://example.com/b" || all[1].Preview != "Alice article first." ||
		all[1].SentenceCount != 2 || all[1].WordCount != 3 || all[1].GrammarCount != 1 {
		t.Fatalf("unexpected alice article summary: %+v", all[1])
	}
	if all[2].ID != aliceSentenceID || all[2].Preview != "Alice sentence one." {
		t.Fatalf("unexpected alice sentence summary: %+v", all[2])
	}
	aliceOnly, _, err := st.ListAdminPassages(ctx, alice.ID, "", 0, 10)
	if err != nil || len(aliceOnly) != 2 {
		t.Fatalf("userId filter = %d items, %v", len(aliceOnly), err)
	}
	articles, _, err := st.ListAdminPassages(ctx, 0, "article", 0, 10)
	if err != nil || len(articles) != 1 || articles[0].ID != aliceArticleID {
		t.Fatalf("kind filter = %+v, %v", articles, err)
	}
	page1, more, err := st.ListAdminPassages(ctx, 0, "", 0, 2)
	if err != nil || len(page1) != 2 || !more {
		t.Fatalf("passages page1 = %d, more=%v, err=%v", len(page1), more, err)
	}
	page2, more, err := st.ListAdminPassages(ctx, 0, "", page1[len(page1)-1].ID, 2)
	if err != nil || len(page2) != 1 || more || page2[0].ID != aliceSentenceID {
		t.Fatalf("passages page2 = %+v, more=%v, err=%v", page2, more, err)
	}

	// Delete one passage: sentences and sentence_words are removed, others stay.
	if err := st.DeleteAdminPassage(ctx, aliceArticleID); err != nil {
		t.Fatalf("DeleteAdminPassage: %v", err)
	}
	if _, err := st.GetPassage(ctx, alice.ID, aliceArticleID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted passage still readable: %v", err)
	}
	var n int
	if err := st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM sentences WHERE passage_id = ?`, aliceArticleID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sentences after delete = %d, %v", n, err)
	}
	if err := st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM sentence_words WHERE sentence_id NOT IN (SELECT id FROM sentences)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("orphan sentence_words after delete = %d, %v", n, err)
	}
	if err := st.DeleteAdminPassage(ctx, 999999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteAdminPassage(unknown) error = %v, want ErrNotFound", err)
	}
	if list, _, _ := st.ListPassages(ctx, bob.ID, "", nil, 10); len(list) != 1 {
		t.Fatalf("bob passage was affected: %+v", list)
	}

	// Wordbook: all users, newest id first.
	wb, more, err := st.ListAdminWordbook(ctx, 0, "", 0, 10)
	if err != nil || more || len(wb) != 3 {
		t.Fatalf("ListAdminWordbook = %d items, more=%v, err=%v", len(wb), more, err)
	}
	if wb[0].Username != "bob" || wb[0].Word != "cherry" || wb[0].Translation != "樱桃" || wb[0].Source != "extension" || wb[0].Status != "new" {
		t.Fatalf("unexpected bob wordbook item: %+v", wb[0])
	}
	if wb[1].Username != "alice" || wb[1].Word != "banana" || wb[2].Username != "alice" || wb[2].Word != "apple" {
		t.Fatalf("unexpected wordbook order: %+v", wb)
	}
	aliceWb, _, err := st.ListAdminWordbook(ctx, alice.ID, "", 0, 10)
	if err != nil || len(aliceWb) != 2 {
		t.Fatalf("userId filter wordbook = %d, %v", len(aliceWb), err)
	}
	byWord, _, err := st.ListAdminWordbook(ctx, 0, "ban", 0, 10)
	if err != nil || len(byWord) != 1 || byWord[0].Word != "banana" {
		t.Fatalf("q=ban = %+v, %v", byWord, err)
	}
	byTranslation, _, err := st.ListAdminWordbook(ctx, 0, "苹果", 0, 10)
	if err != nil || len(byTranslation) != 1 || byTranslation[0].Word != "apple" {
		t.Fatalf("q=苹果 = %+v, %v", byTranslation, err)
	}
	if wild, _, err := st.ListAdminWordbook(ctx, 0, "%", 0, 10); err != nil || len(wild) != 0 {
		t.Fatalf("q=%% should be escaped: %+v, %v", wild, err)
	}
	wbPage1, more, err := st.ListAdminWordbook(ctx, 0, "", 0, 1)
	if err != nil || len(wbPage1) != 1 || !more {
		t.Fatalf("wordbook page1 = %d, more=%v, err=%v", len(wbPage1), more, err)
	}
	wbPage2, more, err := st.ListAdminWordbook(ctx, 0, "", wbPage1[0].ID, 10)
	if err != nil || len(wbPage2) != 2 || more {
		t.Fatalf("wordbook page2 = %+v, more=%v, err=%v", wbPage2, more, err)
	}
	appleItem := wb[2]
	if err := st.DeleteAdminWordbook(ctx, appleItem.ID); err != nil {
		t.Fatalf("DeleteAdminWordbook: %v", err)
	}
	if items, _, _ := st.ListWordbook(ctx, alice.ID, "", nil, nil, 50); len(items) != 1 || items[0].Word != "banana" {
		t.Fatalf("alice wordbook after admin delete = %+v", items)
	}
	if err := st.DeleteAdminWordbook(ctx, 999999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteAdminWordbook(unknown) error = %v, want ErrNotFound", err)
	}

	// Overview counts reflect the current state.
	counts, err := st.OverviewCounts(ctx, "2026-12-22")
	if err != nil {
		t.Fatalf("OverviewCounts: %v", err)
	}
	if counts.Users.Total != 2 || counts.Users.Active != 2 || counts.Users.Pending != 0 || counts.Users.Disabled != 0 || counts.Users.Admins != 0 {
		t.Fatalf("overview users = %+v", counts.Users)
	}
	if counts.Packs != 0 || counts.Words != 0 || counts.Grammar != 0 {
		t.Fatalf("overview content = packs:%d words:%d grammar:%d, want 0/0/0", counts.Packs, counts.Words, counts.Grammar)
	}
	if counts.Passages != 2 || counts.Sentences != 2 || counts.Wordbook != 2 {
		t.Fatalf("overview submissions = passages:%d sentences:%d wordbook:%d, want 2/2/2", counts.Passages, counts.Sentences, counts.Wordbook)
	}
	if counts.CheckinsTotal != 2 || counts.CheckinsToday != 1 {
		t.Fatalf("overview checkins = total:%d today:%d, want 2/1", counts.CheckinsTotal, counts.CheckinsToday)
	}
}

func TestSettings(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	if _, err := st.GetSetting(ctx, "registration_mode"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing setting error = %v, want ErrNotFound", err)
	}
	if mode, err := st.GetRegistrationMode(ctx); err != nil || mode != model.RegistrationOpen {
		t.Fatalf("default registration mode = %q, %v, want open", mode, err)
	}
	inserted, err := st.InitRegistrationMode(ctx, model.RegistrationClosed, t1)
	if err != nil || !inserted {
		t.Fatalf("InitRegistrationMode = %v, %v, want inserted", inserted, err)
	}
	if v, err := st.GetSetting(ctx, "registration_mode"); err != nil || v != model.RegistrationClosed {
		t.Fatalf("stored mode = %q, %v", v, err)
	}
	inserted, err = st.InitRegistrationMode(ctx, model.RegistrationOpen, t2)
	if err != nil || inserted {
		t.Fatalf("second InitRegistrationMode = %v, %v, want not inserted", inserted, err)
	}
	if mode, _ := st.GetRegistrationMode(ctx); mode != model.RegistrationClosed {
		t.Fatalf("mode = %q, want closed", mode)
	}
	if err := st.SetRegistrationMode(ctx, model.RegistrationApproval, t2); err != nil {
		t.Fatalf("SetRegistrationMode: %v", err)
	}
	if mode, _ := st.GetRegistrationMode(ctx); mode != model.RegistrationApproval {
		t.Fatalf("mode = %q, want approval", mode)
	}
	if err := st.SetRegistrationMode(ctx, "bogus", t2); err == nil {
		t.Fatalf("SetRegistrationMode accepted an invalid mode")
	}
	if _, err := st.InitRegistrationMode(ctx, "bogus", t2); err == nil {
		t.Fatalf("InitRegistrationMode accepted an invalid mode")
	}
	// An invalid stored value falls back to open.
	if err := st.SetSetting(ctx, "registration_mode", "weird", t3); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if mode, _ := st.GetRegistrationMode(ctx); mode != model.RegistrationOpen {
		t.Fatalf("invalid stored mode should fall back to open, got %q", mode)
	}
	// Generic settings round-trip.
	if err := st.SetSetting(ctx, "other_key", "v1", t1); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if v, err := st.GetSetting(ctx, "other_key"); err != nil || v != "v1" {
		t.Fatalf("GetSetting = %q, %v", v, err)
	}
	if err := st.SetSetting(ctx, "other_key", "v2", t2); err != nil {
		t.Fatalf("SetSetting update: %v", err)
	}
	if v, _ := st.GetSetting(ctx, "other_key"); v != "v2" {
		t.Fatalf("GetSetting after update = %q, want v2", v)
	}
}
