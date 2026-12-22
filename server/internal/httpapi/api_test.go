package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/config"
	"github.com/kesry-mobile/snow-english/server/internal/httpapi"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/seed"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

const (
	testVersion = "0.4.0"
	testCommit  = "abc1234"
	testBuiltAt = "2026-12-22T00:00:00Z"
	// testPassword satisfies the 8-128 character policy.
	testPassword = "snow-test-password-1"
)

type testEnv struct {
	t      *testing.T
	server *httptest.Server
	store  *store.Store
	cfg    *config.Config
}

type apiUser struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	DailyGoal   int    `json:"dailyGoal"`
	CreatedAt   string `json:"createdAt"`
}

type authResponse struct {
	Token string  `json:"token"`
	User  apiUser `json:"user"`
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type apiResponse struct {
	status int
	body   []byte
	header http.Header
}

func newTestEnv(t *testing.T, mutate func(*config.Config)) *testEnv {
	return newTestEnvWithOptions(t, mutate, nil)
}

// newTestEnvWithOptions is newTestEnv with a hook to adjust the httpapi
// Options (for example to inject an Enricher).
func newTestEnvWithOptions(t *testing.T, mutate func(*config.Config), mutateOpts func(*httpapi.Options)) *testEnv {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "snow-test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	if err := seed.Seed(context.Background(), st); err != nil {
		t.Fatalf("seed: %v", err)
	}
	cfg := &config.Config{
		Addr:        ":0",
		JWTSecret:   "test-jwt-secret-0123456789abcdef0123456789abcdef",
		JWTTTL:      time.Hour,
		CORSOrigins: []string{"*"},
		Seed:        true,
		LoginRate:   0,
		LogLevel:    "error",
	}
	if mutate != nil {
		mutate(cfg)
	}
	opts := httpapi.Options{
		Store:   st,
		Config:  cfg,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: testVersion,
		Commit:  testCommit,
		BuiltAt: testBuiltAt,
	}
	if mutateOpts != nil {
		mutateOpts(&opts)
	}
	handler := httpapi.New(opts)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return &testEnv{t: t, server: ts, store: st, cfg: cfg}
}

// do performs a JSON request against the test server. body may be nil.
func (e *testEnv) do(method, path, token string, body any) apiResponse {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	return e.doRaw(method, path, token, reader)
}

func (e *testEnv) doRaw(method, path, token string, reader io.Reader) apiResponse {
	e.t.Helper()
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response body: %v", err)
	}
	return apiResponse{status: resp.StatusCode, body: raw, header: resp.Header}
}

func (e *testEnv) register(username, displayName string) authResponse {
	e.t.Helper()
	body := map[string]any{"username": username, "password": testPassword}
	if displayName != "" {
		body["displayName"] = displayName
	}
	resp := e.do(http.MethodPost, "/api/v1/auth/register", "", body)
	assertStatus(e.t, resp, http.StatusCreated)
	out := decodeBody[authResponse](e.t, resp.body)
	if out.Token == "" {
		e.t.Fatalf("register returned an empty token")
	}
	return out
}

func decodeBody[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode JSON %q: %v", string(raw), err)
	}
	return v
}

func assertStatus(t *testing.T, resp apiResponse, want int) {
	t.Helper()
	if resp.status != want {
		t.Fatalf("status = %d, want %d; body = %s", resp.status, want, resp.body)
	}
}

func assertErrorCode(t *testing.T, resp apiResponse, wantStatus int, wantCode string) {
	t.Helper()
	assertStatus(t, resp, wantStatus)
	if ct := resp.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("error response Content-Type = %q, want application/json", ct)
	}
	env := decodeBody[errorResponse](t, resp.body)
	if env.Error.Code != wantCode {
		t.Fatalf("error code = %q, want %q; body = %s", env.Error.Code, wantCode, resp.body)
	}
	if strings.TrimSpace(env.Error.Message) == "" {
		t.Fatalf("error message is empty; body = %s", resp.body)
	}
}

func assertRFC3339(t *testing.T, field, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("%s = %q is not RFC3339: %v", field, value, err)
	}
	if parsed.Location() != time.UTC {
		t.Fatalf("%s = %q is not UTC", field, value)
	}
	return parsed
}

func withQuery(path string, kv map[string]string) string {
	values := url.Values{}
	for k, v := range kv {
		values.Set(k, v)
	}
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}

// seedVersion returns the embedded content version for assertions.
func seedVersion(t *testing.T) string {
	t.Helper()
	v, err := seed.ContentVersion()
	if err != nil {
		t.Fatalf("ContentVersion: %v", err)
	}
	return v
}

type manifestResponse struct {
	Packs []struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Level       string `json:"level"`
		WordCount   int    `json:"wordCount"`
		Version     string `json:"version"`
		UpdatedAt   string `json:"updatedAt"`
	} `json:"packs"`
	GrammarVersion string `json:"grammarVersion"`
	GrammarCount   int    `json:"grammarCount"`
	ContentVersion string `json:"contentVersion"`
	ServerVersion  string `json:"serverVersion"`
}

type wordsPage struct {
	Items      []model.Word `json:"items"`
	NextCursor string       `json:"nextCursor"`
	Version    string       `json:"version"`
}

func TestSystemEndpoints(t *testing.T) {
	env := newTestEnv(t, nil)

	resp := env.do(http.MethodGet, "/healthz", "", nil)
	assertStatus(t, resp, http.StatusOK)
	health := decodeBody[struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		Time    string `json:"time"`
	}](t, resp.body)
	if health.Status != "ok" || health.Version != testVersion {
		t.Fatalf("unexpected health payload: %+v", health)
	}
	assertRFC3339(t, "time", health.Time)

	resp = env.do(http.MethodGet, "/api/v1/version", "", nil)
	assertStatus(t, resp, http.StatusOK)
	version := decodeBody[struct {
		Version        string `json:"version"`
		Commit         string `json:"commit"`
		BuiltAt        string `json:"builtAt"`
		ContentVersion string `json:"contentVersion"`
	}](t, resp.body)
	if version.Version != testVersion || version.Commit != testCommit || version.BuiltAt != testBuiltAt {
		t.Fatalf("unexpected version payload: %+v", version)
	}
	if version.ContentVersion != seedVersion(t) {
		t.Fatalf("contentVersion = %q, want %q", version.ContentVersion, seedVersion(t))
	}
}

func TestUnknownRoutesReturnJSON404(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/unknown", auth.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/unknown", "", nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/unknown", "", nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1", "", nil), http.StatusNotFound, "NOT_FOUND")
}

func TestRegisterAndLogin(t *testing.T) {
	env := newTestEnv(t, nil)

	// Successful registration.
	resp := env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "alice", "password": testPassword, "displayName": "Alice",
	})
	assertStatus(t, resp, http.StatusCreated)
	created := decodeBody[authResponse](t, resp.body)
	if created.Token == "" {
		t.Fatalf("register response has no token")
	}
	if created.User.ID <= 0 || created.User.Username != "alice" || created.User.DisplayName != "Alice" || created.User.DailyGoal != 20 {
		t.Fatalf("unexpected user: %+v", created.User)
	}
	assertRFC3339(t, "createdAt", created.User.CreatedAt)
	if strings.Contains(string(resp.body), "password") {
		t.Fatalf("register response leaks password fields: %s", resp.body)
	}

	// Duplicate username.
	resp = env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "alice", "password": testPassword,
	})
	assertErrorCode(t, resp, http.StatusConflict, "USERNAME_TAKEN")

	// Default display name.
	resp = env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "bob_01", "password": testPassword,
	})
	assertStatus(t, resp, http.StatusCreated)
	bob := decodeBody[authResponse](t, resp.body)
	if bob.User.DisplayName != "bob_01" {
		t.Fatalf("displayName = %q, want username by default", bob.User.DisplayName)
	}

	// Validation errors.
	badRequests := []map[string]any{
		{"username": "ab", "password": testPassword},
		{"username": "alice!", "password": testPassword},
		{"username": "has space", "password": testPassword},
		{"username": strings.Repeat("a", 33), "password": testPassword},
		{"username": "charlie", "password": "short7"},
		{"username": "charlie", "password": strings.Repeat("p", 129)},
		{"username": "charlie", "password": testPassword, "displayName": strings.Repeat("n", 65)},
		{},
	}
	for i, body := range badRequests {
		resp = env.do(http.MethodPost, "/api/v1/auth/register", "", body)
		assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
		_ = i
	}
	// Malformed JSON.
	resp = env.doRaw(http.MethodPost, "/api/v1/auth/register", "", strings.NewReader("{not json"))
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")

	// Login failures.
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "alice", "password": "wrong-password"})
	assertErrorCode(t, resp, http.StatusUnauthorized, "INVALID_CREDENTIALS")
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "nobody", "password": testPassword})
	assertErrorCode(t, resp, http.StatusUnauthorized, "INVALID_CREDENTIALS")
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "alice"})
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")

	// Successful login returns a working token.
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "alice", "password": testPassword})
	assertStatus(t, resp, http.StatusOK)
	loggedIn := decodeBody[authResponse](t, resp.body)
	if loggedIn.Token == "" || loggedIn.User.ID != created.User.ID {
		t.Fatalf("unexpected login response: %+v", loggedIn)
	}
	resp = env.do(http.MethodGet, "/api/v1/me", loggedIn.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	me := decodeBody[struct {
		apiUser
		Stats struct {
			Streak       int `json:"streak"`
			TotalLearned int `json:"totalLearned"`
			DueToday     int `json:"dueToday"`
		} `json:"stats"`
	}](t, resp.body)
	if me.ID != created.User.ID || me.Username != "alice" || me.Stats.Streak != 0 || me.Stats.TotalLearned != 0 || me.Stats.DueToday != 0 {
		t.Fatalf("unexpected /me payload: %+v", me)
	}
}

func TestMeEndpoints(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	resp := env.do(http.MethodGet, "/api/v1/me", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	me := decodeBody[struct {
		apiUser
		Stats map[string]int `json:"stats"`
	}](t, resp.body)
	if me.ID != auth.User.ID || me.DisplayName != "Alice" || me.DailyGoal != 20 {
		t.Fatalf("unexpected /me: %+v", me)
	}
	for _, key := range []string{"streak", "totalLearned", "dueToday"} {
		if _, ok := me.Stats[key]; !ok {
			t.Fatalf("/me stats missing %q: %+v", key, me.Stats)
		}
	}

	// PATCH updates only the provided fields.
	resp = env.do(http.MethodPatch, "/api/v1/me", auth.Token, map[string]any{"displayName": "Alice W"})
	assertStatus(t, resp, http.StatusOK)
	patched := decodeBody[map[string]any](t, resp.body)
	if patched["displayName"] != "Alice W" || patched["dailyGoal"] != float64(20) {
		t.Fatalf("unexpected PATCH /me result: %v", patched)
	}
	if _, hasStats := patched["stats"]; hasStats {
		t.Fatalf("PATCH /me must not include stats: %s", resp.body)
	}
	if _, hasPassword := patched["passwordHash"]; hasPassword {
		t.Fatalf("PATCH /me leaks password hash: %s", resp.body)
	}

	resp = env.do(http.MethodPatch, "/api/v1/me", auth.Token, map[string]any{"dailyGoal": 30})
	assertStatus(t, resp, http.StatusOK)
	patched = decodeBody[map[string]any](t, resp.body)
	if patched["displayName"] != "Alice W" || patched["dailyGoal"] != float64(30) {
		t.Fatalf("unexpected PATCH /me result: %v", patched)
	}

	// Empty patch is a no-op.
	resp = env.do(http.MethodPatch, "/api/v1/me", auth.Token, map[string]any{})
	assertStatus(t, resp, http.StatusOK)

	// GET reflects the changes.
	resp = env.do(http.MethodGet, "/api/v1/me", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	me = decodeBody[struct {
		apiUser
		Stats map[string]int `json:"stats"`
	}](t, resp.body)
	if me.DisplayName != "Alice W" || me.DailyGoal != 30 {
		t.Fatalf("/me did not reflect the update: %+v", me)
	}

	// Validation.
	for _, body := range []map[string]any{
		{"dailyGoal": 4},
		{"dailyGoal": 501},
		{"dailyGoal": 0},
		{"displayName": ""},
		{"displayName": "   "},
		{"displayName": strings.Repeat("x", 65)},
	} {
		resp = env.do(http.MethodPatch, "/api/v1/me", auth.Token, body)
		assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")
	}
	resp = env.doRaw(http.MethodPatch, "/api/v1/me", auth.Token, strings.NewReader("{"))
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")

	// Unauthenticated and invalid tokens.
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", "not-a-token", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", auth.Token+"x", nil), http.StatusUnauthorized, "UNAUTHORIZED")
}

func TestContentEndpoints(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")
	version := seedVersion(t)

	// Manifest.
	resp := env.do(http.MethodGet, "/api/v1/content/manifest", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	manifest := decodeBody[manifestResponse](t, resp.body)
	if manifest.ServerVersion != testVersion {
		t.Errorf("serverVersion = %q, want %q", manifest.ServerVersion, testVersion)
	}
	if manifest.ContentVersion != version || manifest.GrammarVersion != version {
		t.Errorf("versions = %q/%q, want %q", manifest.ContentVersion, manifest.GrammarVersion, version)
	}
	if manifest.GrammarCount < 20 {
		t.Errorf("grammarCount = %d, want at least 20", manifest.GrammarCount)
	}
	if len(manifest.Packs) != 5 {
		t.Fatalf("manifest has %d packs, want 5", len(manifest.Packs))
	}
	wordCounts := map[string]int{}
	for _, p := range manifest.Packs {
		if p.Code == "" || p.Name == "" || p.Description == "" || p.Level == "" {
			t.Errorf("pack has empty fields: %+v", p)
		}
		if p.WordCount <= 0 {
			t.Errorf("pack %s wordCount = %d", p.Code, p.WordCount)
		}
		if p.Version != version {
			t.Errorf("pack %s version = %q, want %q", p.Code, p.Version, version)
		}
		assertRFC3339(t, "pack updatedAt", p.UpdatedAt)
		wordCounts[p.Code] = p.WordCount
	}

	// Paginate all words of the primary pack with limit=7.
	var (
		collected []model.Word
		cursor    string
		pages     int
	)
	for {
		query := map[string]string{"limit": "7"}
		if cursor != "" {
			query["cursor"] = cursor
		}
		resp = env.do(http.MethodGet, withQuery("/api/v1/packs/primary/words", query), auth.Token, nil)
		assertStatus(t, resp, http.StatusOK)
		page := decodeBody[wordsPage](t, resp.body)
		if page.Version != version {
			t.Errorf("words page version = %q, want %q", page.Version, version)
		}
		if len(page.Items) == 0 {
			t.Fatalf("page %d was empty before the end", pages+1)
		}
		if len(page.Items) > 7 {
			t.Fatalf("page returned %d items, want at most 7", len(page.Items))
		}
		collected = append(collected, page.Items...)
		pages++
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
		if pages > 20 {
			t.Fatalf("pagination did not terminate")
		}
	}
	if len(collected) != wordCounts["primary"] {
		t.Fatalf("paged %d words, manifest says %d", len(collected), wordCounts["primary"])
	}
	if pages < 2 {
		t.Fatalf("expected multiple pages with limit=7, got %d", pages)
	}
	for i, w := range collected {
		if i > 0 && w.ID <= collected[i-1].ID {
			t.Fatalf("word ids must be ascending: %d after %d", w.ID, collected[i-1].ID)
		}
		if w.PackCode != "primary" {
			t.Fatalf("word %d has packCode %q", w.ID, w.PackCode)
		}
		if w.Headword == "" || len(w.Definitions) == 0 {
			t.Fatalf("word %d is incomplete: %+v", w.ID, w)
		}
		if w.Phrases == nil || w.Tags == nil {
			t.Fatalf("word %d has null JSON arrays: %+v", w.ID, w)
		}
		if w.Version != version {
			t.Fatalf("word %d version = %q, want %q", w.ID, w.Version, version)
		}
		assertRFC3339(t, "word updatedAt", w.UpdatedAt)
	}

	// Word detail.
	first := collected[0]
	resp = env.do(http.MethodGet, "/api/v1/words/"+strconv.FormatInt(first.ID, 10), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	detail := decodeBody[model.Word](t, resp.body)
	if detail.ID != first.ID || detail.Headword != first.Headword || len(detail.Definitions) != len(first.Definitions) {
		t.Fatalf("word detail mismatch: %+v vs %+v", detail, first)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/words/999999", auth.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/words/abc", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/words/0", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Pack errors.
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/packs/missing/words", auth.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/packs/primary/words?limit=abc", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/packs/primary/words?limit=0", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/packs/primary/words?limit=-5", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/packs/primary/words?since=not-a-time", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/packs/primary/words?cursor=!!!", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/packs/primary/words?cursor=bm90LWpzb24=", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// limit is clamped to 500 and returns everything available.
	resp = env.do(http.MethodGet, "/api/v1/packs/primary/words?limit=9999", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	all := decodeBody[wordsPage](t, resp.body)
	if len(all.Items) != wordCounts["primary"] || all.NextCursor != "" {
		t.Fatalf("limit clamp returned %d items, nextCursor=%q", len(all.Items), all.NextCursor)
	}

	// since in the future returns an empty JSON array, not null.
	resp = env.do(http.MethodGet, withQuery("/api/v1/packs/primary/words", map[string]string{"since": "2999-01-01T00:00:00Z"}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if !strings.Contains(string(resp.body), `"items":[]`) {
		t.Fatalf("empty page must encode items as []: %s", resp.body)
	}
	empty := decodeBody[wordsPage](t, resp.body)
	if len(empty.Items) != 0 || empty.NextCursor != "" {
		t.Fatalf("since future returned %d items", len(empty.Items))
	}

	// since with a UTC offset is normalized and accepted.
	resp = env.do(http.MethodGet, withQuery("/api/v1/packs/primary/words", map[string]string{"since": "2999-01-01T08:00:00+08:00"}), auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)

	// Grammar list.
	resp = env.do(http.MethodGet, "/api/v1/grammar", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	grammar := decodeBody[struct {
		Items      []model.GrammarSummary `json:"items"`
		NextCursor string                 `json:"nextCursor"`
		Version    string                 `json:"version"`
	}](t, resp.body)
	if len(grammar.Items) != manifest.GrammarCount {
		t.Fatalf("grammar list returned %d items, manifest says %d", len(grammar.Items), manifest.GrammarCount)
	}
	if grammar.NextCursor != "" || grammar.Version != version {
		t.Fatalf("unexpected grammar page metadata: nextCursor=%q version=%q", grammar.NextCursor, grammar.Version)
	}
	for _, g := range grammar.Items {
		if g.ID <= 0 || g.Title == "" || g.Summary == "" || g.Level == "" {
			t.Fatalf("incomplete grammar summary: %+v", g)
		}
		assertRFC3339(t, "grammar updatedAt", g.UpdatedAt)
	}

	// Level filter.
	resp = env.do(http.MethodGet, "/api/v1/grammar?level=primary", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	filtered := decodeBody[struct {
		Items []model.GrammarSummary `json:"items"`
	}](t, resp.body)
	if len(filtered.Items) < 5 {
		t.Fatalf("primary grammar has %d items, want at least 5", len(filtered.Items))
	}
	for _, g := range filtered.Items {
		if g.Level != "primary" {
			t.Fatalf("level filter leaked %q", g.Level)
		}
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/grammar?level=unknown", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Grammar pagination.
	page1 := env.do(http.MethodGet, "/api/v1/grammar?limit=5", auth.Token, nil)
	assertStatus(t, page1, http.StatusOK)
	firstPage := decodeBody[struct {
		Items      []model.GrammarSummary `json:"items"`
		NextCursor string                 `json:"nextCursor"`
	}](t, page1.body)
	if len(firstPage.Items) != 5 || firstPage.NextCursor == "" {
		t.Fatalf("expected a full first grammar page with a cursor, got %d items cursor=%q", len(firstPage.Items), firstPage.NextCursor)
	}
	page2 := env.do(http.MethodGet, withQuery("/api/v1/grammar", map[string]string{"limit": "5", "cursor": firstPage.NextCursor}), auth.Token, nil)
	assertStatus(t, page2, http.StatusOK)
	secondPage := decodeBody[struct {
		Items []model.GrammarSummary `json:"items"`
	}](t, page2.body)
	if len(secondPage.Items) != 5 || secondPage.Items[0].ID <= firstPage.Items[4].ID {
		t.Fatalf("second grammar page is wrong: %+v", secondPage.Items)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/grammar?limit=abc", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/grammar?cursor=bad", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Grammar detail.
	detailResp := env.do(http.MethodGet, "/api/v1/grammar/"+strconv.FormatInt(grammar.Items[0].ID, 10), auth.Token, nil)
	assertStatus(t, detailResp, http.StatusOK)
	point := decodeBody[model.GrammarPoint](t, detailResp.body)
	if point.ID != grammar.Items[0].ID || point.Title == "" || len(point.Sections) == 0 || len(point.Examples) == 0 || point.Tips == nil {
		t.Fatalf("incomplete grammar detail: %+v", point)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/grammar/999999", auth.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/grammar/abc", auth.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
}
