package httpapi_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

type wordbookItem struct {
	ID          int64  `json:"id"`
	ClientID    string `json:"clientId"`
	Word        string `json:"word"`
	Translation string `json:"translation"`
	Phonetic    string `json:"phonetic"`
	Context     string `json:"context"`
	SourceURL   string `json:"sourceUrl"`
	Source      string `json:"source"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

type wordbookSyncResponse struct {
	Accepted   int `json:"accepted"`
	Duplicates int `json:"duplicates"`
	Items      []struct {
		ClientID string `json:"clientId"`
		ID       int64  `json:"id"`
		Status   string `json:"status"`
	} `json:"items"`
}

type wordbookListResponse struct {
	Items      []wordbookItem `json:"items"`
	NextCursor string         `json:"nextCursor"`
}

type progressListResponse struct {
	Items      []model.Progress `json:"items"`
	NextCursor string           `json:"nextCursor"`
}

func TestWordbookFlow(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	full := map[string]any{
		"clientId":    "0b0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40",
		"word":        "abandon",
		"translation": "放弃；抛弃",
		"phonetic":    "/əˈbændən/",
		"context":     "They abandoned the plan.",
		"sourceUrl":   "https://example.com/article",
		"source":      "extension",
		"capturedAt":  "2026-12-22T08:00:00Z",
	}
	minimal := map[string]any{"clientId": "c2", "word": "benefit"}

	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", auth.Token, map[string]any{"items": []any{full, minimal}})
	assertStatus(t, resp, http.StatusOK)
	synced := decodeBody[wordbookSyncResponse](t, resp.body)
	if synced.Accepted != 2 || synced.Duplicates != 0 || len(synced.Items) != 2 {
		t.Fatalf("unexpected sync result: %+v", synced)
	}
	for i, item := range synced.Items {
		if item.Status != "new" || item.ID <= 0 {
			t.Fatalf("unexpected item %d: %+v", i, item)
		}
	}
	if synced.Items[0].ClientID != full["clientId"] || synced.Items[1].ClientID != "c2" {
		t.Fatalf("sync results out of order: %+v", synced.Items)
	}
	firstID := synced.Items[0].ID

	// Replaying the exact same batch is idempotent.
	resp = env.do(http.MethodPost, "/api/v1/wordbook/sync", auth.Token, map[string]any{"items": []any{full, minimal}})
	assertStatus(t, resp, http.StatusOK)
	replay := decodeBody[wordbookSyncResponse](t, resp.body)
	if replay.Accepted != 0 || replay.Duplicates != 2 {
		t.Fatalf("replay accepted=%d duplicates=%d, want 0/2", replay.Accepted, replay.Duplicates)
	}
	for i, item := range replay.Items {
		if item.Status != "duplicate" || item.ID != synced.Items[i].ID {
			t.Fatalf("replay item %d = %+v, want duplicate with id %d", i, item, synced.Items[i].ID)
		}
	}

	// List.
	resp = env.do(http.MethodGet, "/api/v1/wordbook", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	list := decodeBody[wordbookListResponse](t, resp.body)
	if len(list.Items) != 2 || list.NextCursor != "" {
		t.Fatalf("wordbook list = %d items, nextCursor=%q", len(list.Items), list.NextCursor)
	}
	var got wordbookItem
	for _, it := range list.Items {
		if it.ID == firstID {
			got = it
		}
	}
	if got.ClientID != full["clientId"] || got.Word != "abandon" || got.Translation != "放弃；抛弃" ||
		got.Phonetic != "/əˈbændən/" || got.Context != "They abandoned the plan." ||
		got.SourceURL != "https://example.com/article" || got.Source != "extension" || got.Status != "new" {
		t.Fatalf("unexpected wordbook item: %+v", got)
	}
	assertRFC3339(t, "createdAt", got.CreatedAt)
	assertRFC3339(t, "updatedAt", got.UpdatedAt)
	for _, it := range list.Items {
		if it.ClientID == "c2" && it.Source != "extension" {
			t.Fatalf("missing source should default to extension, got %q", it.Source)
		}
	}

	// Same clientId twice within one batch: one new, one duplicate.
	resp = env.do(http.MethodPost, "/api/v1/wordbook/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "c3", "word": "capture"},
		map[string]any{"clientId": "c3", "word": "capture"},
	}})
	assertStatus(t, resp, http.StatusOK)
	batch := decodeBody[wordbookSyncResponse](t, resp.body)
	if batch.Accepted != 1 || batch.Duplicates != 1 || len(batch.Items) != 2 {
		t.Fatalf("batch duplicate result: %+v", batch)
	}
	if batch.Items[0].Status != "new" || batch.Items[1].Status != "duplicate" || batch.Items[0].ID != batch.Items[1].ID {
		t.Fatalf("batch duplicate items: %+v", batch.Items)
	}

	// Status filter.
	resp = env.do(http.MethodGet, "/api/v1/wordbook?status=new", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	newItems := decodeBody[wordbookListResponse](t, resp.body)
	if len(newItems.Items) != 3 {
		t.Fatalf("status=new returned %d items, want 3", len(newItems.Items))
	}

	// PATCH status.
	resp = env.do(http.MethodPatch, "/api/v1/wordbook/"+strconv.FormatInt(firstID, 10), auth.Token, map[string]any{"status": "mastered"})
	assertStatus(t, resp, http.StatusOK)
	patched := decodeBody[wordbookItem](t, resp.body)
	if patched.ID != firstID || patched.Status != "mastered" || patched.CreatedAt != got.CreatedAt {
		t.Fatalf("unexpected patched item: %+v", patched)
	}
	assertRFC3339(t, "patched updatedAt", patched.UpdatedAt)

	resp = env.do(http.MethodGet, "/api/v1/wordbook?status=mastered", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	mastered := decodeBody[wordbookListResponse](t, resp.body)
	if len(mastered.Items) != 1 || mastered.Items[0].ID != firstID {
		t.Fatalf("status=mastered returned %+v", mastered.Items)
	}
	resp = env.do(http.MethodGet, "/api/v1/wordbook?status=learning", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if !strings.Contains(string(resp.body), `"items":[]`) {
		t.Fatalf("empty wordbook list must encode items as []: %s", resp.body)
	}

	// PATCH validation and ownership.
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/wordbook/"+strconv.FormatInt(firstID, 10), auth.Token, map[string]any{"status": "bogus"}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/wordbook/"+strconv.FormatInt(firstID, 10), auth.Token, map[string]any{}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/wordbook/999999", auth.Token, map[string]any{"status": "learning"}), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/wordbook/abc", auth.Token, map[string]any{"status": "learning"}), http.StatusBadRequest, "BAD_REQUEST")

	bob := env.register("bob", "Bob")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/wordbook/"+strconv.FormatInt(firstID, 10), bob.Token, map[string]any{"status": "learning"}), http.StatusNotFound, "NOT_FOUND")
	resp = env.do(http.MethodGet, "/api/v1/wordbook", bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	bobList := decodeBody[wordbookListResponse](t, resp.body)
	if len(bobList.Items) != 0 {
		t.Fatalf("bob sees alice's wordbook items: %+v", bobList.Items)
	}
	// The same clientId is independent per user.
	resp = env.do(http.MethodPost, "/api/v1/wordbook/sync", bob.Token, map[string]any{"items": []any{full}})
	assertStatus(t, resp, http.StatusOK)
	bobSync := decodeBody[wordbookSyncResponse](t, resp.body)
	if bobSync.Accepted != 1 || bobSync.Items[0].ID == firstID {
		t.Fatalf("bob sync should create a new row: %+v", bobSync)
	}

	// Request validation.
	tooMany := make([]any, 101)
	for i := range tooMany {
		tooMany[i] = map[string]any{"clientId": "x" + strconv.Itoa(i), "word": "w"}
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/wordbook/sync", auth.Token, map[string]any{"items": tooMany}), http.StatusBadRequest, "BAD_REQUEST")
	for _, item := range []map[string]any{
		{"word": "no-client-id"},
		{"clientId": "no-word"},
		{"clientId": "too-long", "word": strings.Repeat("w", 201)},
		{"clientId": "bad-source", "word": "w", "source": "other"},
		{"clientId": "  ", "word": "w"},
		{"clientId": "bad-word", "word": "   "},
	} {
		assertErrorCode(t, env.do(http.MethodPost, "/api/v1/wordbook/sync", auth.Token, map[string]any{"items": []any{item}}), http.StatusBadRequest, "BAD_REQUEST")
	}
	assertErrorCode(t, env.doRaw(http.MethodPost, "/api/v1/wordbook/sync", auth.Token, strings.NewReader("{")), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/wordbook?status=bogus", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/wordbook?cursor=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/wordbook?since=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/wordbook?limit=0", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Cursor pagination with limit=1.
	var (
		seen   = map[int64]bool{}
		cursor string
		pages  int
	)
	for {
		path := "/api/v1/wordbook?limit=1"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		resp = env.do(http.MethodGet, path, auth.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		page := decodeBody[wordbookListResponse](t, resp.body)
		if len(page.Items) != 1 {
			t.Fatalf("limit=1 page returned %d items", len(page.Items))
		}
		if seen[page.Items[0].ID] {
			t.Fatalf("cursor pagination repeated item %d", page.Items[0].ID)
		}
		seen[page.Items[0].ID] = true
		pages++
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
		if pages > 10 {
			t.Fatalf("pagination did not terminate")
		}
	}
	if len(seen) != 3 || pages != 3 {
		t.Fatalf("paged %d unique items over %d pages, want 3/3", len(seen), pages)
	}
}

func TestProgressFlow(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	lastReviewed := "2026-12-22T08:00:00Z"
	items := []any{
		map[string]any{
			"wordId": 1, "state": "learning", "dueAt": "2026-12-25T08:00:00Z",
			"intervalDays": 3, "ease": 2.5, "repetitions": 2, "lapses": 0,
			"lastReviewedAt": lastReviewed,
		},
		map[string]any{
			"wordId": 2, "state": "new", "dueAt": "2026-12-22T08:00:00Z",
			"intervalDays": 0, "repetitions": 0, "lapses": 0,
		},
	}
	resp := env.do(http.MethodPost, "/api/v1/progress/sync", auth.Token, map[string]any{"items": items})
	assertStatus(t, resp, http.StatusOK)
	synced := decodeBody[struct {
		Accepted  int    `json:"accepted"`
		UpdatedAt string `json:"updatedAt"`
	}](t, resp.body)
	if synced.Accepted != 2 {
		t.Fatalf("accepted = %d, want 2", synced.Accepted)
	}
	assertRFC3339(t, "updatedAt", synced.UpdatedAt)

	resp = env.do(http.MethodGet, "/api/v1/progress", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	list := decodeBody[progressListResponse](t, resp.body)
	if len(list.Items) != 2 || list.NextCursor != "" {
		t.Fatalf("progress list = %d items, nextCursor=%q", len(list.Items), list.NextCursor)
	}
	byWord := map[int64]model.Progress{}
	for _, p := range list.Items {
		byWord[p.WordID] = p
	}
	p1, ok := byWord[1]
	if !ok || p1.State != "learning" || p1.DueAt != "2026-12-25T08:00:00Z" || p1.IntervalDays != 3 ||
		p1.Ease != 2.5 || p1.Repetitions != 2 || p1.Lapses != 0 {
		t.Fatalf("unexpected progress for word 1: %+v", p1)
	}
	if p1.LastReviewedAt == nil || *p1.LastReviewedAt != lastReviewed {
		t.Fatalf("lastReviewedAt = %v, want %s", p1.LastReviewedAt, lastReviewed)
	}
	assertRFC3339(t, "updatedAt", p1.UpdatedAt)
	p2, ok := byWord[2]
	if !ok || p2.State != "new" || p2.Ease != 2.5 || p2.LastReviewedAt != nil {
		t.Fatalf("unexpected progress for word 2: %+v", p2)
	}

	// Upsert updates in place and reports one accepted item.
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{
			"wordId": 1, "state": "review", "dueAt": "2026-12-28T08:00:00Z",
			"intervalDays": 6, "ease": 2.7, "repetitions": 3, "lapses": 1,
		},
	}})
	assertStatus(t, resp, http.StatusOK)
	upserted := decodeBody[struct {
		Accepted int `json:"accepted"`
	}](t, resp.body)
	if upserted.Accepted != 1 {
		t.Fatalf("upsert accepted = %d, want 1", upserted.Accepted)
	}
	resp = env.do(http.MethodGet, "/api/v1/progress", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	list = decodeBody[progressListResponse](t, resp.body)
	if len(list.Items) != 2 {
		t.Fatalf("progress rows = %d after upsert, want 2", len(list.Items))
	}
	for _, p := range list.Items {
		if p.WordID == 1 && (p.State != "review" || p.Ease != 2.7 || p.IntervalDays != 6 || p.Repetitions != 3 || p.Lapses != 1 || p.LastReviewedAt != nil) {
			t.Fatalf("progress for word 1 was not updated: %+v", p)
		}
	}

	// since in the future returns no rows.
	resp = env.do(http.MethodGet, "/api/v1/progress?since=2999-01-01T00:00:00Z", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if !strings.Contains(string(resp.body), `"items":[]`) {
		t.Fatalf("empty progress list must encode items as []: %s", resp.body)
	}

	// Cursor pagination with limit=1.
	var (
		seen   = map[int64]bool{}
		cursor string
		pages  int
	)
	for {
		path := "/api/v1/progress?limit=1"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		resp = env.do(http.MethodGet, path, auth.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		page := decodeBody[progressListResponse](t, resp.body)
		if len(page.Items) != 1 {
			t.Fatalf("limit=1 page returned %d items", len(page.Items))
		}
		if seen[page.Items[0].WordID] {
			t.Fatalf("cursor pagination repeated word %d", page.Items[0].WordID)
		}
		seen[page.Items[0].WordID] = true
		pages++
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
		if pages > 10 {
			t.Fatalf("pagination did not terminate")
		}
	}
	if len(seen) != 2 || pages != 2 {
		t.Fatalf("paged %d words over %d pages, want 2/2", len(seen), pages)
	}

	// Validation.
	tooMany := make([]any, 501)
	for i := range tooMany {
		tooMany[i] = map[string]any{"wordId": i + 1, "state": "new", "dueAt": "2026-12-22T08:00:00Z"}
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/progress/sync", auth.Token, map[string]any{"items": tooMany}), http.StatusBadRequest, "BAD_REQUEST")
	for _, item := range []map[string]any{
		{"wordId": 0, "state": "new", "dueAt": "2026-12-22T08:00:00Z"},
		{"wordId": 1, "state": "unknown", "dueAt": "2026-12-22T08:00:00Z"},
		{"wordId": 1, "state": "new"},
		{"wordId": 1, "state": "new", "dueAt": "not-a-time"},
		{"wordId": 1, "state": "new", "dueAt": "2026-12-22T08:00:00Z", "intervalDays": -1},
		{"wordId": 1, "state": "new", "dueAt": "2026-12-22T08:00:00Z", "ease": -2},
		{"wordId": 1, "state": "new", "dueAt": "2026-12-22T08:00:00Z", "repetitions": -1},
		{"wordId": 1, "state": "new", "dueAt": "2026-12-22T08:00:00Z", "lapses": -1},
		{"wordId": 1, "state": "new", "dueAt": "2026-12-22T08:00:00Z", "lastReviewedAt": "yesterday"},
	} {
		assertErrorCode(t, env.do(http.MethodPost, "/api/v1/progress/sync", auth.Token, map[string]any{"items": []any{item}}), http.StatusBadRequest, "BAD_REQUEST")
	}
	assertErrorCode(t, env.doRaw(http.MethodPost, "/api/v1/progress/sync", auth.Token, strings.NewReader("[]")), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/progress?since=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/progress?cursor=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/progress?limit=0", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Progress is per user.
	bob := env.register("bob", "Bob")
	resp = env.do(http.MethodGet, "/api/v1/progress", bob.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	bobList := decodeBody[progressListResponse](t, resp.body)
	if len(bobList.Items) != 0 {
		t.Fatalf("bob sees alice's progress: %+v", bobList.Items)
	}
}

func TestCheckinsAndStatsFlow(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	dayBefore := now.AddDate(0, 0, -2).Format("2006-01-02")

	type checkinResult struct {
		Checkin model.Checkin `json:"checkin"`
		Streak  int           `json:"streak"`
	}

	// First check-in today: 10 + 15 >= 20 -> goal met.
	resp := env.do(http.MethodPost, "/api/v1/checkins", auth.Token, map[string]any{
		"date": today, "learnedCount": 10, "reviewedCount": 15, "correctCount": 22, "wrongCount": 3, "durationSec": 600,
	})
	assertStatus(t, resp, http.StatusOK)
	res := decodeBody[checkinResult](t, resp.body)
	if res.Checkin.Date != today || res.Checkin.LearnedCount != 10 || res.Checkin.ReviewedCount != 15 ||
		res.Checkin.CorrectCount != 22 || res.Checkin.WrongCount != 3 || res.Checkin.DurationSec != 600 || !res.Checkin.GoalMet {
		t.Fatalf("unexpected checkin: %+v", res.Checkin)
	}
	if res.Streak != 1 {
		t.Fatalf("streak = %d, want 1", res.Streak)
	}

	// Same day resubmission updates the row (5 + 5 < 20 -> goal not met).
	resp = env.do(http.MethodPost, "/api/v1/checkins", auth.Token, map[string]any{
		"date": today, "learnedCount": 5, "reviewedCount": 5, "correctCount": 8, "wrongCount": 2, "durationSec": 300,
	})
	assertStatus(t, resp, http.StatusOK)
	res = decodeBody[checkinResult](t, resp.body)
	if res.Checkin.LearnedCount != 5 || res.Checkin.ReviewedCount != 5 || res.Checkin.GoalMet || res.Streak != 1 {
		t.Fatalf("same-day update failed: %+v", res)
	}

	// Yesterday and the day before extend the streak.
	resp = env.do(http.MethodPost, "/api/v1/checkins", auth.Token, map[string]any{"date": yesterday, "learnedCount": 10, "reviewedCount": 10})
	assertStatus(t, resp, http.StatusOK)
	if res = decodeBody[checkinResult](t, resp.body); res.Streak != 2 {
		t.Fatalf("streak after yesterday = %d, want 2", res.Streak)
	}
	resp = env.do(http.MethodPost, "/api/v1/checkins", auth.Token, map[string]any{"date": dayBefore, "learnedCount": 20, "reviewedCount": 0})
	assertStatus(t, resp, http.StatusOK)
	if res = decodeBody[checkinResult](t, resp.body); res.Streak != 3 {
		t.Fatalf("streak after day before = %d, want 3", res.Streak)
	}

	// GET /checkins with range.
	resp = env.do(http.MethodGet, withQuery("/api/v1/checkins", map[string]string{"from": yesterday, "to": today}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	listed := decodeBody[struct {
		Items  []model.Checkin `json:"items"`
		Streak int             `json:"streak"`
	}](t, resp.body)
	if len(listed.Items) != 2 || listed.Streak != 3 {
		t.Fatalf("range list = %d items, streak %d", len(listed.Items), listed.Streak)
	}
	if listed.Items[0].Date != yesterday || listed.Items[1].Date != today {
		t.Fatalf("checkins not ordered ascending: %+v", listed.Items)
	}
	if listed.Items[1].GoalMet {
		t.Fatalf("today should not meet the default goal of 20 (5+5)")
	}
	resp = env.do(http.MethodGet, "/api/v1/checkins", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	allCheckins := decodeBody[struct {
		Items []model.Checkin `json:"items"`
	}](t, resp.body)
	if len(allCheckins.Items) != 3 {
		t.Fatalf("all checkins = %d items, want 3", len(allCheckins.Items))
	}

	// Progress affects totalLearned / masteredCount / dueToday.
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", auth.Token, map[string]any{"items": []any{
		map[string]any{"wordId": 1, "state": "learning", "dueAt": now.AddDate(0, 0, -1).Format(time.RFC3339)},
		map[string]any{"wordId": 2, "state": "mastered", "dueAt": now.AddDate(0, 0, -1).Format(time.RFC3339)},
	}})
	assertStatus(t, resp, http.StatusOK)

	// Lowering the daily goal changes goalMet for existing check-ins.
	resp = env.do(http.MethodPatch, "/api/v1/me", auth.Token, map[string]any{"dailyGoal": 10})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodGet, withQuery("/api/v1/checkins", map[string]string{"from": yesterday, "to": today}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	listed = decodeBody[struct {
		Items  []model.Checkin `json:"items"`
		Streak int             `json:"streak"`
	}](t, resp.body)
	if !listed.Items[0].GoalMet || !listed.Items[1].GoalMet {
		t.Fatalf("goalMet should follow the updated daily goal of 10: %+v", listed.Items)
	}

	// Stats summary.
	resp = env.do(http.MethodGet, "/api/v1/stats/summary", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	stats := decodeBody[model.StatsSummary](t, resp.body)
	if stats.Streak != 3 || stats.LongestStreak != 3 {
		t.Fatalf("streak/longest = %d/%d, want 3/3", stats.Streak, stats.LongestStreak)
	}
	if stats.TotalLearned != 2 || stats.MasteredCount != 1 {
		t.Fatalf("totalLearned/masteredCount = %d/%d, want 2/1", stats.TotalLearned, stats.MasteredCount)
	}
	if stats.Today.Learned != 5 || stats.Today.Reviewed != 5 || stats.Today.Correct != 8 || stats.Today.Wrong != 2 ||
		stats.Today.DurationSec != 300 || !stats.Today.GoalMet {
		t.Fatalf("unexpected today stats: %+v", stats.Today)
	}
	if len(stats.Last7Days) != 7 {
		t.Fatalf("last7Days length = %d, want 7", len(stats.Last7Days))
	}
	if stats.Last7Days[6].Date != today || stats.Last7Days[5].Date != yesterday || stats.Last7Days[4].Date != dayBefore {
		t.Fatalf("last7Days dates are wrong: %+v", stats.Last7Days)
	}
	if stats.Last7Days[0].Date != now.AddDate(0, 0, -6).Format("2006-01-02") {
		t.Fatalf("first last7Days date = %s", stats.Last7Days[0].Date)
	}
	if stats.Last7Days[6].Learned != 5 || !stats.Last7Days[6].GoalMet {
		t.Fatalf("today entry in last7Days is wrong: %+v", stats.Last7Days[6])
	}
	if stats.Last7Days[5].Learned != 10 || !stats.Last7Days[5].GoalMet {
		t.Fatalf("yesterday entry in last7Days is wrong: %+v", stats.Last7Days[5])
	}
	// Days without a check-in are present with zeros and goalMet=false.
	for i := 0; i < 4; i++ {
		entry := stats.Last7Days[i]
		if entry.Learned != 0 || entry.Reviewed != 0 || entry.DurationSec != 0 || entry.GoalMet {
			t.Fatalf("empty day %d should be zeroed: %+v", i, entry)
		}
	}

	// /me stats reflect streak and progress.
	resp = env.do(http.MethodGet, "/api/v1/me", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	me := decodeBody[struct {
		apiUser
		Stats struct {
			Streak       int `json:"streak"`
			TotalLearned int `json:"totalLearned"`
			DueToday     int `json:"dueToday"`
		} `json:"stats"`
	}](t, resp.body)
	if me.Stats.Streak != 3 || me.Stats.TotalLearned != 2 || me.Stats.DueToday != 1 {
		t.Fatalf("unexpected /me stats: %+v", me.Stats)
	}

	// Validation.
	for _, body := range []map[string]any{
		{"date": "2026/12/22"},
		{"date": "2026-13-40"},
		{"date": today, "learnedCount": -1},
		{"date": today, "reviewedCount": -1},
		{"date": today, "correctCount": -1},
		{"date": today, "wrongCount": -1},
		{"date": today, "durationSec": -1},
		{"date": today, "durationSec": 100000},
		{},
	} {
		assertErrorCode(t, env.do(http.MethodPost, "/api/v1/checkins", auth.Token, body), http.StatusBadRequest, "BAD_REQUEST")
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/checkins?from=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/checkins?to=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
}

func TestSinceIncrementalFilters(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")
	ctx := context.Background()

	// Wordbook: two rows with controlled timestamps.
	_, _, _, err := env.store.SyncWordbook(ctx, auth.User.ID, []model.WordbookInput{
		{ClientID: "old", Word: "old", Source: "extension"},
	}, "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
	_, _, _, err = env.store.SyncWordbook(ctx, auth.User.ID, []model.WordbookInput{
		{ClientID: "new", Word: "new", Source: "extension"},
	}, "2026-01-02T00:00:00Z")
	if err != nil {
		t.Fatalf("SyncWordbook: %v", err)
	}
	resp := env.do(http.MethodGet, withQuery("/api/v1/wordbook", map[string]string{"since": "2026-01-01T12:00:00Z"}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	list := decodeBody[wordbookListResponse](t, resp.body)
	if len(list.Items) != 1 || list.Items[0].ClientID != "new" {
		t.Fatalf("wordbook since filter returned %+v", list.Items)
	}
	// Strictly greater: an equal timestamp is excluded.
	resp = env.do(http.MethodGet, withQuery("/api/v1/wordbook", map[string]string{"since": "2026-01-02T00:00:00Z"}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if list = decodeBody[wordbookListResponse](t, resp.body); len(list.Items) != 0 {
		t.Fatalf("since equal to updatedAt must exclude the row: %+v", list.Items)
	}

	// Progress: two rows with controlled timestamps.
	_, err = env.store.SyncProgress(ctx, auth.User.ID, []model.ProgressInput{
		{WordID: 1, State: "learning", DueAt: "2026-01-05T00:00:00Z", Ease: 2.5},
	}, "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("SyncProgress: %v", err)
	}
	_, err = env.store.SyncProgress(ctx, auth.User.ID, []model.ProgressInput{
		{WordID: 2, State: "review", DueAt: "2026-01-06T00:00:00Z", Ease: 2.5},
	}, "2026-01-02T00:00:00Z")
	if err != nil {
		t.Fatalf("SyncProgress: %v", err)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/progress", map[string]string{"since": "2026-01-01T12:00:00Z"}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	progress := decodeBody[progressListResponse](t, resp.body)
	if len(progress.Items) != 1 || progress.Items[0].WordID != 2 {
		t.Fatalf("progress since filter returned %+v", progress.Items)
	}

	// Pack words: insert a word with a far-future updatedAt and filter with since.
	if err := env.store.UpsertWord(ctx, model.Word{
		PackCode: "primary", Headword: "zzz-incremental", PartOfSpeech: "n.",
		Definitions: []model.Definition{{Pos: "n.", Meaning: "增量测试"}},
		Phrases:     []model.Phrase{}, Tags: []string{"primary"}, Difficulty: 1,
		Version: "test", UpdatedAt: "2999-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("UpsertWord: %v", err)
	}
	resp = env.do(http.MethodGet, withQuery("/api/v1/packs/primary/words", map[string]string{"since": "2998-01-01T00:00:00Z"}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	words := decodeBody[wordsPage](t, resp.body)
	if len(words.Items) != 1 || words.Items[0].Headword != "zzz-incremental" {
		t.Fatalf("words since filter returned %+v", words.Items)
	}
}

// TestCheckinsFollowClientTimezone sends check-ins dated with the client's
// local calendar together with X-Timezone-Offset. The offset is picked so that
// the client's date differs from the UTC date while the test runs: east of
// UTC the local date is ahead after 12:00 UTC, west of UTC it lags behind
// before 12:00 UTC.
func TestCheckinsFollowClientTimezone(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	offset := 720
	if time.Now().UTC().Hour() < 12 {
		offset = -720
	}
	zone := time.FixedZone("", offset*60)
	local := time.Now().In(zone)
	localToday := local.Format(model.DateLayout)
	localYesterday := local.AddDate(0, 0, -1).Format(model.DateLayout)
	utcToday := time.Now().UTC().Format(model.DateLayout)
	if localToday == utcToday {
		t.Fatalf("test setup: local date %s must differ from the UTC date %s", localToday, utcToday)
	}
	// doHeaders passes the headers verbatim, so the bearer token is added here.
	zoneHeaders := func(rawOffset string) map[string]string {
		headers := map[string]string{"Authorization": "Bearer " + auth.Token}
		if rawOffset != "" {
			headers["X-Timezone-Offset"] = rawOffset
		}
		return headers
	}
	withZone := zoneHeaders(strconv.Itoa(offset))

	type checkinResult struct {
		Checkin model.Checkin `json:"checkin"`
		Streak  int           `json:"streak"`
	}

	// A check-in for the client's local today counts as today right away.
	resp := env.doHeaders(http.MethodPost, "/api/v1/checkins", withZone, map[string]any{
		"date": localToday, "learnedCount": 10, "reviewedCount": 15, "correctCount": 22, "wrongCount": 3, "durationSec": 600,
	})
	assertStatus(t, resp, http.StatusOK)
	result := decodeBody[checkinResult](t, resp.body)
	if result.Checkin.Date != localToday || !result.Checkin.GoalMet || result.Streak != 1 {
		t.Fatalf("check-in for the local today %s = %+v, want streak 1", localToday, result)
	}

	// Yesterday's local check-in extends the streak.
	resp = env.doHeaders(http.MethodPost, "/api/v1/checkins", withZone, map[string]any{
		"date": localYesterday, "learnedCount": 5,
	})
	assertStatus(t, resp, http.StatusOK)
	if result = decodeBody[checkinResult](t, resp.body); result.Streak != 2 {
		t.Fatalf("streak after yesterday's check-in = %d, want 2", result.Streak)
	}

	// GET /checkins and GET /me follow the same calendar.
	resp = env.doHeaders(http.MethodGet, "/api/v1/checkins", withZone, nil)
	assertStatus(t, resp, http.StatusOK)
	if listed := decodeBody[struct {
		Streak int `json:"streak"`
	}](t, resp.body); listed.Streak != 2 {
		t.Fatalf("GET /checkins streak = %d, want 2", listed.Streak)
	}
	resp = env.doHeaders(http.MethodGet, "/api/v1/me", withZone, nil)
	assertStatus(t, resp, http.StatusOK)
	if me := decodeBody[struct {
		Stats struct {
			Streak int `json:"streak"`
		} `json:"stats"`
	}](t, resp.body); me.Stats.Streak != 2 {
		t.Fatalf("GET /me streak = %d, want 2", me.Stats.Streak)
	}

	// The summary reports today and the last-7-days window in the client's
	// calendar.
	resp = env.doHeaders(http.MethodGet, "/api/v1/stats/summary", withZone, nil)
	assertStatus(t, resp, http.StatusOK)
	summary := decodeBody[model.StatsSummary](t, resp.body)
	if summary.Streak != 2 || summary.LongestStreak != 2 {
		t.Fatalf("summary streak/longest = %d/%d, want 2/2", summary.Streak, summary.LongestStreak)
	}
	if summary.Today.Learned != 10 || summary.Today.Reviewed != 15 || summary.Today.DurationSec != 600 || !summary.Today.GoalMet {
		t.Fatalf("summary today = %+v, want the check-in for %s", summary.Today, localToday)
	}
	if len(summary.Last7Days) != 7 || summary.Last7Days[6].Date != localToday || summary.Last7Days[5].Date != localYesterday {
		t.Fatalf("last7Days must end at %s: %+v", localToday, summary.Last7Days)
	}
	if summary.Last7Days[5].Learned != 5 || summary.Last7Days[4].Learned != 0 {
		t.Fatalf("last7Days entries are wrong: %+v", summary.Last7Days)
	}

	// The header accepts the documented range and ignores anything else.
	for _, minutes := range []int{-720, 840} {
		headers := zoneHeaders(strconv.Itoa(minutes))
		want := time.Now().In(time.FixedZone("", minutes*60)).Format(model.DateLayout)
		resp = env.doHeaders(http.MethodGet, "/api/v1/stats/summary", headers, nil)
		assertStatus(t, resp, http.StatusOK)
		if got := decodeBody[model.StatsSummary](t, resp.body).Last7Days[6].Date; got != want {
			t.Fatalf("X-Timezone-Offset %d: last7Days ends at %s, want %s", minutes, got, want)
		}
	}
	for _, raw := range []string{"", "abc", "12.5", "900", "-800"} {
		headers := zoneHeaders(raw)
		resp = env.doHeaders(http.MethodGet, "/api/v1/stats/summary", headers, nil)
		assertStatus(t, resp, http.StatusOK)
		if got := decodeBody[model.StatsSummary](t, resp.body).Last7Days[6].Date; got != utcToday {
			t.Fatalf("X-Timezone-Offset %q: last7Days ends at %s, want the UTC date %s", raw, got, utcToday)
		}
	}

	// Without the header the server evaluates the check-ins against the UTC
	// calendar, which is what used to hide the local-today check-in. When the
	// local date is ahead, only the local-yesterday check-in (= UTC today)
	// counts and the streak is 1; when the local date lags behind, UTC today has
	// no check-in and the streak runs through yesterday and the day before.
	wantStreak := 2
	if utcToday == localYesterday {
		wantStreak = 1
	}
	resp = env.do(http.MethodGet, "/api/v1/stats/summary", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	summary = decodeBody[model.StatsSummary](t, resp.body)
	if summary.Last7Days[6].Date != utcToday || summary.Streak != wantStreak {
		t.Fatalf("UTC summary = today %s streak %d, want %s and %d", summary.Last7Days[6].Date, summary.Streak, utcToday, wantStreak)
	}
	// When the local date is ahead, the UTC "today" is the local yesterday
	// (learned 5); when it lags behind, the UTC "today" has no check-in.
	wantToday := 0
	if utcToday == localYesterday {
		wantToday = 5
	}
	if summary.Today.Learned != wantToday {
		t.Fatalf("UTC summary today = %+v, want learned %d", summary.Today, wantToday)
	}
}
