package httpapi_test

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/kesry-mobile/snow-english/server/internal/auth"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// ---- admin test helpers and response types ----

type adminUserStats struct {
	Wordbook int `json:"wordbook"`
	Passages int `json:"passages"`
	Checkins int `json:"checkins"`
}

type adminUserItem struct {
	ID          int64          `json:"id"`
	Username    string         `json:"username"`
	DisplayName string         `json:"displayName"`
	Role        string         `json:"role"`
	Status      string         `json:"status"`
	DailyGoal   int            `json:"dailyGoal"`
	CreatedAt   string         `json:"createdAt"`
	UpdatedAt   string         `json:"updatedAt"`
	Stats       adminUserStats `json:"stats"`
}

type adminUsersResp struct {
	Items      []adminUserItem `json:"items"`
	NextCursor string          `json:"nextCursor"`
}

type adminOverviewResp struct {
	Users struct {
		Total    int `json:"total"`
		Active   int `json:"active"`
		Pending  int `json:"pending"`
		Disabled int `json:"disabled"`
		Admins   int `json:"admins"`
	} `json:"users"`
	Content struct {
		Packs   int `json:"packs"`
		Words   int `json:"words"`
		Grammar int `json:"grammar"`
	} `json:"content"`
	Submissions struct {
		Passages  int `json:"passages"`
		Sentences int `json:"sentences"`
		Wordbook  int `json:"wordbook"`
	} `json:"submissions"`
	Checkins struct {
		Total int `json:"total"`
		Today int `json:"today"`
	} `json:"checkins"`
	RegistrationMode string `json:"registrationMode"`
	ServerVersion    string `json:"serverVersion"`
	ContentVersion   string `json:"contentVersion"`
}

type adminPassageItem struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"userId"`
	Username      string `json:"username"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	SourceURL     string `json:"sourceUrl"`
	Preview       string `json:"preview"`
	SentenceCount int    `json:"sentenceCount"`
	WordCount     int    `json:"wordCount"`
	GrammarCount  int    `json:"grammarCount"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

type adminPassagesResp struct {
	Items      []adminPassageItem `json:"items"`
	NextCursor string             `json:"nextCursor"`
}

type adminWordbookItem struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"userId"`
	Username    string `json:"username"`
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

type adminWordbookResp struct {
	Items      []adminWordbookItem `json:"items"`
	NextCursor string              `json:"nextCursor"`
}

type adminPackItem struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Level       string `json:"level"`
	SortOrder   int    `json:"sortOrder"`
	WordCount   int    `json:"wordCount"`
	Version     string `json:"version"`
	UpdatedAt   string `json:"updatedAt"`
}

type adminPacksResp struct {
	Items []adminPackItem `json:"items"`
}

type adminWordItem struct {
	ID           int64              `json:"id"`
	PackCode     string             `json:"packCode"`
	Headword     string             `json:"headword"`
	PhoneticUk   string             `json:"phoneticUk"`
	PhoneticUs   string             `json:"phoneticUs"`
	PartOfSpeech string             `json:"partOfSpeech"`
	Definitions  []model.Definition `json:"definitions"`
	Phrases      []model.Phrase     `json:"phrases"`
	Tags         []string           `json:"tags"`
	Difficulty   int                `json:"difficulty"`
	AudioURL     string             `json:"audioUrl"`
	Version      string             `json:"version"`
	UpdatedAt    string             `json:"updatedAt"`
	Source       string             `json:"source"`
}

type adminWordsResp struct {
	Items      []adminWordItem `json:"items"`
	NextCursor string          `json:"nextCursor"`
}

type adminGrammarSummaryItem struct {
	ID        int64  `json:"id"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	UpdatedAt string `json:"updatedAt"`
	Source    string `json:"source"`
}

type adminGrammarListResp struct {
	Items      []adminGrammarSummaryItem `json:"items"`
	NextCursor string                    `json:"nextCursor"`
}

type adminGrammarItem struct {
	ID        int64                   `json:"id"`
	Level     string                  `json:"level"`
	Title     string                  `json:"title"`
	Summary   string                  `json:"summary"`
	Sections  []model.GrammarSection  `json:"sections"`
	Examples  []model.GrammarExample  `json:"examples"`
	Tips      []string                `json:"tips"`
	UpdatedAt string                  `json:"updatedAt"`
	Source    string                  `json:"source"`
}

type adminSettingsResp struct {
	RegistrationMode string `json:"registrationMode"`
}

type registerResponse struct {
	Token   string `json:"token"`
	Pending bool   `json:"pending"`
	User    struct {
		ID          int64  `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Role        string `json:"role"`
		Status      string `json:"status"`
		DailyGoal   int    `json:"dailyGoal"`
		CreatedAt   string `json:"createdAt"`
	} `json:"user"`
}

type loginResponse struct {
	Token string `json:"token"`
	User  struct {
		ID          int64  `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Role        string `json:"role"`
		Status      string `json:"status"`
		DailyGoal   int    `json:"dailyGoal"`
		CreatedAt   string `json:"createdAt"`
	} `json:"user"`
}

// createAdmin inserts an active admin directly and returns a login response
// with a usable token.
func (e *testEnv) createAdmin(username, password string) loginResponse {
	e.t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		e.t.Fatalf("HashPassword: %v", err)
	}
	if _, err := e.store.CreateUserWithOptions(context.Background(), store.NewUser{
		Username:     username,
		PasswordHash: hash,
		DisplayName:  username,
		Role:         model.RoleAdmin,
		Status:       model.StatusActive,
	}); err != nil {
		e.t.Fatalf("create admin user: %v", err)
	}
	resp := e.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": username, "password": password})
	assertStatus(e.t, resp, http.StatusOK)
	out := decodeBody[loginResponse](e.t, resp.body)
	if out.Token == "" {
		e.t.Fatalf("admin login returned an empty token")
	}
	return out
}

// doNoRedirect performs a request without following redirects.
func (e *testEnv) doNoRedirect(method, path string) (*http.Response, string) {
	e.t.Helper()
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(method, e.server.URL+path, nil)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response body: %v", err)
	}
	return resp, string(raw)
}

func idPath(prefix string, id int64) string {
	return prefix + strconv.FormatInt(id, 10)
}

func TestRegistrationModes(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()

	// Default mode is open: registration returns a token and an active user.
	open := env.register("open_user", "Open User")
	resp := env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "open_user", "password": testPassword})
	assertStatus(t, resp, http.StatusOK)
	login := decodeBody[loginResponse](t, resp.body)
	if login.Token == "" || login.User.Role != "user" || login.User.Status != "active" {
		t.Fatalf("open-mode login = %+v", login)
	}
	resp = env.do(http.MethodGet, "/api/v1/me", open.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	me := decodeBody[struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}](t, resp.body)
	if me.Role != "user" || me.Status != "active" {
		t.Fatalf("GET /me role/status = %q/%q, want user/active", me.Role, me.Status)
	}

	// approval mode: registration creates a pending user without a token.
	if err := env.store.SetRegistrationMode(ctx, model.RegistrationApproval, model.Now()); err != nil {
		t.Fatalf("SetRegistrationMode: %v", err)
	}
	resp = env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "pending_user", "password": testPassword, "displayName": "Pending User",
	})
	assertStatus(t, resp, http.StatusCreated)
	pending := decodeBody[registerResponse](t, resp.body)
	if pending.Token != "" || !pending.Pending || pending.User.ID <= 0 {
		t.Fatalf("approval registration = %+v", pending)
	}
	if pending.User.Role != "user" || pending.User.Status != "pending" || pending.User.DisplayName != "Pending User" {
		t.Fatalf("pending user = %+v", pending.User)
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "pending_user", "password": testPassword,
	}), http.StatusForbidden, "ACCOUNT_PENDING")

	// An admin approves the pending user, after which login succeeds.
	admin := env.createAdmin("root_admin", testPassword)
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", pending.User.ID), admin.Token, map[string]any{"status": "active"})
	assertStatus(t, resp, http.StatusOK)
	if approved := decodeBody[adminUserItem](t, resp.body); approved.Status != "active" {
		t.Fatalf("approved user status = %q", approved.Status)
	}
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "pending_user", "password": testPassword})
	assertStatus(t, resp, http.StatusOK)
	if decodeBody[loginResponse](t, resp.body).Token == "" {
		t.Fatalf("approved user login returned an empty token")
	}

	// closed mode: registration is rejected.
	if err := env.store.SetRegistrationMode(ctx, model.RegistrationClosed, model.Now()); err != nil {
		t.Fatalf("SetRegistrationMode(closed): %v", err)
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username": "closed_user", "password": testPassword,
	}), http.StatusForbidden, "REGISTRATION_CLOSED")

	// The settings API switches modes at runtime.
	resp = env.do(http.MethodPatch, "/api/v1/admin/settings", admin.Token, map[string]any{"registrationMode": "open"})
	assertStatus(t, resp, http.StatusOK)
	if got := decodeBody[adminSettingsResp](t, resp.body); got.RegistrationMode != "open" {
		t.Fatalf("PATCH settings = %+v", got)
	}
	env.register("open_again", "Open Again")
	resp = env.do(http.MethodPatch, "/api/v1/admin/settings", admin.Token, map[string]any{"registrationMode": "approval"})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{"username": "pending2", "password": testPassword})
	assertStatus(t, resp, http.StatusCreated)
	if p := decodeBody[registerResponse](t, resp.body); !p.Pending || p.Token != "" {
		t.Fatalf("approval via settings = %+v", p)
	}
}

func TestLoginStatusAndTokenInvalidation(t *testing.T) {
	env := newTestEnv(t, nil)
	admin := env.createAdmin("root_admin", testPassword)
	alice := env.register("alice", "Alice")

	// Disable alice: login and the already-issued token are both rejected.
	resp := env.do(http.MethodPatch, idPath("/api/v1/admin/users/", alice.User.ID), admin.Token, map[string]any{"status": "disabled"})
	assertStatus(t, resp, http.StatusOK)
	if got := decodeBody[adminUserItem](t, resp.body); got.Status != "disabled" {
		t.Fatalf("alice status = %q, want disabled", got.Status)
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "alice", "password": testPassword,
	}), http.StatusForbidden, "ACCOUNT_DISABLED")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", alice.Token, nil), http.StatusForbidden, "ACCOUNT_DISABLED")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/content/manifest", alice.Token, nil), http.StatusForbidden, "ACCOUNT_DISABLED")
	// A wrong password still reports invalid credentials.
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "alice", "password": "wrong-password",
	}), http.StatusUnauthorized, "INVALID_CREDENTIALS")

	// Re-enabling restores access for the existing token.
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", alice.User.ID), admin.Token, map[string]any{"status": "active"})
	assertStatus(t, resp, http.StatusOK)
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", alice.Token, nil), http.StatusOK)

	// A pending account is rejected with ACCOUNT_PENDING.
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", alice.User.ID), admin.Token, map[string]any{"status": "pending"})
	assertStatus(t, resp, http.StatusOK)
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", alice.Token, nil), http.StatusForbidden, "ACCOUNT_PENDING")
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "alice", "password": testPassword,
	}), http.StatusForbidden, "ACCOUNT_PENDING")
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", alice.User.ID), admin.Token, map[string]any{"status": "active"})
	assertStatus(t, resp, http.StatusOK)
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", alice.Token, nil), http.StatusOK)

	// A token for a user that no longer exists is rejected with 401.
	ghostToken, err := auth.IssueToken([]byte(env.cfg.JWTSecret), time.Hour, 999999, 0)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", ghostToken, nil), http.StatusUnauthorized, "UNAUTHORIZED")

	// Deleting a user invalidates their token and credentials.
	bob := env.register("bob", "Bob")
	resp = env.do(http.MethodDelete, idPath("/api/v1/admin/users/", bob.User.ID), admin.Token, nil)
	assertStatus(t, resp, http.StatusNoContent)
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", bob.Token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "bob", "password": testPassword,
	}), http.StatusUnauthorized, "INVALID_CREDENTIALS")
}

// legacyToken signs a token without a "ver" claim, exactly like the tokens
// issued before token versions existed.
func legacyToken(t *testing.T, secret string, userID int64) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		Issuer:    "snow-english",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign legacy token: %v", err)
	}
	return signed
}

// loginAs signs in with the given credentials and returns the response.
func (e *testEnv) loginAs(username, password string) loginResponse {
	e.t.Helper()
	resp := e.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": username, "password": password})
	assertStatus(e.t, resp, http.StatusOK)
	return decodeBody[loginResponse](e.t, resp.body)
}

func TestChangePassword(t *testing.T) {
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")
	const newPath = "/api/v1/auth/change-password"
	const newPassword = "{{SECRET_newpw123}}"

	// The endpoint requires a token.
	assertErrorCode(t, env.do(http.MethodPost, newPath, "", map[string]any{
		"currentPassword": testPassword, "newPassword": newPassword,
	}), http.StatusUnauthorized, "UNAUTHORIZED")

	// The new password must satisfy the length policy; the current one is
	// irrelevant while the request is malformed.
	for _, body := range []map[string]any{
		{"currentPassword": testPassword, "newPassword": "short"},
		{"currentPassword": testPassword, "newPassword": strings.Repeat("p", 129)},
		{"currentPassword": testPassword},
		{},
	} {
		assertErrorCode(t, env.do(http.MethodPost, newPath, alice.Token, body), http.StatusBadRequest, "BAD_REQUEST")
	}
	// A valid new password without the current password is treated like a
	// wrong current password (400, still not a 401).
	assertErrorCode(t, env.do(http.MethodPost, newPath, alice.Token, map[string]any{"newPassword": newPassword}), http.StatusBadRequest, "INVALID_CURRENT_PASSWORD")
	assertErrorCode(t, env.doRaw(http.MethodPost, newPath, alice.Token, strings.NewReader("{")), http.StatusBadRequest, "BAD_REQUEST")

	// A wrong current password is a 400 with a dedicated code, never a 401
	// (clients log the user out on 401), and the token stays valid.
	resp := env.do(http.MethodPost, newPath, alice.Token, map[string]any{
		"currentPassword": "wrong-password", "newPassword": newPassword,
	})
	assertErrorCode(t, resp, http.StatusBadRequest, "INVALID_CURRENT_PASSWORD")
	if failure := decodeBody[errorResponse](t, resp.body); failure.Error.Message != "当前密码不正确" {
		t.Fatalf("error message = %q, want 当前密码不正确", failure.Error.Message)
	}
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", alice.Token, nil), http.StatusOK)
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "alice", "password": newPassword,
	}), http.StatusUnauthorized, "INVALID_CREDENTIALS")

	// A second device is signed in before the change; it must be logged out
	// by it as well.
	other := env.loginAs("alice", testPassword)

	// Success returns a fresh token for the new password.
	resp = env.do(http.MethodPost, newPath, alice.Token, map[string]any{
		"currentPassword": testPassword, "newPassword": newPassword,
	})
	assertStatus(t, resp, http.StatusOK)
	changed := decodeBody[authResponse](t, resp.body)
	if changed.Token == "" || changed.Token == alice.Token {
		t.Fatalf("change-password did not issue a fresh token: %+v", changed)
	}
	if changed.User.ID != alice.User.ID || changed.User.Username != "alice" {
		t.Fatalf("change-password returned another user: %+v", changed.User)
	}
	if strings.Contains(string(resp.body), "passwordHash") || strings.Contains(string(resp.body), "tokenVersion") {
		t.Fatalf("change-password leaks internal fields: %s", resp.body)
	}

	// Every token issued before the change is rejected; the new one works.
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", alice.Token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", other.Token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	assertErrorCode(t, env.do(http.MethodPost, newPath, other.Token, map[string]any{
		"currentPassword": newPassword, "newPassword": testPassword,
	}), http.StatusUnauthorized, "UNAUTHORIZED")
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", changed.Token, nil), http.StatusOK)

	// The old password no longer works; the new one does.
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"username": "alice", "password": testPassword,
	}), http.StatusUnauthorized, "INVALID_CREDENTIALS")
	fresh := env.loginAs("alice", newPassword)
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", fresh.Token, nil), http.StatusOK)

	// A second change invalidates the tokens of the first one again.
	resp = env.do(http.MethodPost, newPath, changed.Token, map[string]any{
		"currentPassword": newPassword, "newPassword": testPassword,
	})
	assertStatus(t, resp, http.StatusOK)
	again := decodeBody[authResponse](t, resp.body)
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", changed.Token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", fresh.Token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", again.Token, nil), http.StatusOK)
}

func TestAdminPasswordResetInvalidatesTokens(t *testing.T) {
	env := newTestEnv(t, nil)
	admin := env.createAdmin("root_admin", testPassword)
	alice := env.register("alice", "Alice")
	const resetPassword = "{{SECRET_newpw123}}"

	// A token issued before token versions existed has no "ver" claim and
	// counts as version 0, so it keeps working after the upgrade.
	legacy := legacyToken(t, env.cfg.JWTSecret, alice.User.ID)
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", legacy, nil), http.StatusOK)
	// A token carrying a version the user never reached is rejected.
	future, err := auth.IssueToken([]byte(env.cfg.JWTSecret), time.Hour, alice.User.ID, 5)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", future, nil), http.StatusUnauthorized, "UNAUTHORIZED")

	// The admin resets alice's password: every token issued before, including
	// the pre-upgrade one, is rejected on every authenticated endpoint.
	resp := env.do(http.MethodPatch, idPath("/api/v1/admin/users/", alice.User.ID), admin.Token, map[string]any{"password": resetPassword})
	assertStatus(t, resp, http.StatusOK)
	for _, token := range []string{alice.Token, legacy} {
		assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
		assertErrorCode(t, env.do(http.MethodGet, "/api/v1/stats/summary", token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
		assertErrorCode(t, env.do(http.MethodPost, "/api/v1/checkins", token, map[string]any{"date": "2026-12-22"}), http.StatusUnauthorized, "UNAUTHORIZED")
	}
	// The stored version moved on exactly once: a token for version 1 works.
	v1, err := auth.IssueToken([]byte(env.cfg.JWTSecret), time.Hour, alice.User.ID, 1)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", v1, nil), http.StatusOK)

	// A fresh login with the new password yields a working token.
	loggedIn := env.loginAs("alice", resetPassword)
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", loggedIn.Token, nil), http.StatusOK)

	// Edits that do not touch the password leave existing tokens alone.
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", alice.User.ID), admin.Token, map[string]any{"displayName": "Alice R"})
	assertStatus(t, resp, http.StatusOK)
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", loggedIn.Token, nil), http.StatusOK)
	assertStatus(t, env.do(http.MethodGet, "/api/v1/me", v1, nil), http.StatusOK)
	// The admin's own token is unaffected by someone else's reset.
	assertStatus(t, env.do(http.MethodGet, "/api/v1/admin/overview", admin.Token, nil), http.StatusOK)
}

// TestLastAdminProtectionUnderConcurrency demotes two admins by each other at
// the same time. The last-admin check and the update are separate statements,
// so without serialisation both requests could pass the check and leave no
// active admin; with the mutex exactly one succeeds.
func TestLastAdminProtectionUnderConcurrency(t *testing.T) {
	env := newTestEnv(t, nil)
	root := env.createAdmin("root_admin", testPassword)
	resp := env.do(http.MethodPost, "/api/v1/admin/users", root.Token, map[string]any{
		"username": "second_admin", "password": testPassword, "role": "admin",
	})
	assertStatus(t, resp, http.StatusCreated)
	second := env.loginAs("second_admin", testPassword)

	statuses := make(chan int, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, attempt := range []struct {
		token  string
		target int64
	}{
		{root.Token, second.User.ID},
		{second.Token, root.User.ID},
	} {
		wg.Add(1)
		go func(token string, target int64) {
			defer wg.Done()
			<-start
			statuses <- env.do(http.MethodPatch, idPath("/api/v1/admin/users/", target), token, map[string]any{"role": "user"}).status
		}(attempt.token, attempt.target)
	}
	close(start)
	wg.Wait()
	close(statuses)

	var succeeded, refused int
	for status := range statuses {
		switch status {
		case http.StatusOK:
			succeeded++
		// The loser either hit the last-admin rule or was demoted itself
		// before its request was authenticated.
		case http.StatusConflict, http.StatusForbidden:
			refused++
		default:
			t.Fatalf("unexpected status %d from a concurrent demotion", status)
		}
	}
	if succeeded != 1 || refused != 1 {
		t.Fatalf("concurrent demotions: %d succeeded and %d refused, want exactly one of each", succeeded, refused)
	}
	n, err := env.store.CountActiveAdmins(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("active admins after concurrent demotions = %d, %v, want 1", n, err)
	}
	// The surviving admin still has access.
	overview := env.do(http.MethodGet, "/api/v1/admin/users", root.Token, nil)
	overviewSecond := env.do(http.MethodGet, "/api/v1/admin/users", second.Token, nil)
	if (overview.status == http.StatusOK) == (overviewSecond.status == http.StatusOK) {
		t.Fatalf("exactly one admin must still have access: root=%d second=%d", overview.status, overviewSecond.status)
	}
}

func TestAdminAuthorization(t *testing.T) {
	env := newTestEnv(t, nil)
	alice := env.register("alice", "Alice")
	admin := env.createAdmin("root_admin", testPassword)

	// A normal user gets 403 FORBIDDEN on every admin endpoint.
	endpoints := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/admin/overview", nil},
		{http.MethodGet, "/api/v1/admin/users", nil},
		{http.MethodPost, "/api/v1/admin/users", map[string]any{"username": "newbie", "password": testPassword}},
		{http.MethodPatch, "/api/v1/admin/users/1", map[string]any{"displayName": "X"}},
		{http.MethodDelete, "/api/v1/admin/users/1", nil},
		{http.MethodGet, "/api/v1/admin/passages", nil},
		{http.MethodDelete, "/api/v1/admin/passages/1", nil},
		{http.MethodGet, "/api/v1/admin/wordbook", nil},
		{http.MethodDelete, "/api/v1/admin/wordbook/1", nil},
		{http.MethodGet, "/api/v1/admin/packs", nil},
		{http.MethodGet, "/api/v1/admin/words", nil},
		{http.MethodPost, "/api/v1/admin/words", map[string]any{}},
		{http.MethodPut, "/api/v1/admin/words/1", map[string]any{}},
		{http.MethodDelete, "/api/v1/admin/words/1", nil},
		{http.MethodGet, "/api/v1/admin/grammar", nil},
		{http.MethodPost, "/api/v1/admin/grammar", map[string]any{}},
		{http.MethodPut, "/api/v1/admin/grammar/1", map[string]any{}},
		{http.MethodDelete, "/api/v1/admin/grammar/1", nil},
		{http.MethodGet, "/api/v1/admin/settings", nil},
		{http.MethodPatch, "/api/v1/admin/settings", map[string]any{"registrationMode": "open"}},
	}
	for _, ep := range endpoints {
		assertErrorCode(t, env.do(ep.method, ep.path, alice.Token, ep.body), http.StatusForbidden, "FORBIDDEN")
	}

	// The admin can read the overview.
	resp := env.do(http.MethodGet, "/api/v1/admin/overview", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	overview := decodeBody[adminOverviewResp](t, resp.body)
	if overview.Users.Total != 2 || overview.Users.Active != 2 || overview.Users.Pending != 0 || overview.Users.Disabled != 0 || overview.Users.Admins != 1 {
		t.Fatalf("overview users = %+v", overview.Users)
	}
	if overview.Content.Packs != 5 || overview.Content.Words == 0 || overview.Content.Grammar == 0 {
		t.Fatalf("overview content = %+v", overview.Content)
	}
	if overview.RegistrationMode != "open" {
		t.Fatalf("registrationMode = %q, want open", overview.RegistrationMode)
	}
	if overview.ServerVersion != testVersion {
		t.Fatalf("serverVersion = %q, want %q", overview.ServerVersion, testVersion)
	}
	if overview.ContentVersion != seedVersion(t) {
		t.Fatalf("contentVersion = %q, want %q", overview.ContentVersion, seedVersion(t))
	}

	// PATCH /me must not allow escalating role or status.
	resp = env.do(http.MethodPatch, "/api/v1/me", alice.Token, map[string]any{
		"displayName": "Alice", "dailyGoal": 25, "role": "admin", "status": "disabled",
	})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodGet, "/api/v1/me", alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	me := decodeBody[struct {
		Role     string `json:"role"`
		Status   string `json:"status"`
		DailyGoal int    `json:"dailyGoal"`
	}](t, resp.body)
	if me.Role != "user" || me.Status != "active" || me.DailyGoal != 25 {
		t.Fatalf("PATCH /me escalated privileges: %+v", me)
	}
	// alice still cannot reach admin endpoints.
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/admin/overview", alice.Token, nil), http.StatusForbidden, "FORBIDDEN")
}

func TestAdminOverviewCounts(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	admin := env.createAdmin("root_admin", testPassword)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")
	env.register("carol", "Carol")

	// alice: wordbook 2, one article passage with two sentences, today's check-in.
	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "a-w1", "word": "abandon", "translation": "放弃", "source": "extension"},
		map[string]any{"clientId": "a-w2", "word": "ability", "translation": "能力", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodPost, "/api/v1/passages/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{
			"collectWords": false, "clientId": "a-p1", "kind": "article", "title": "Alice article",
			"translation": "爱丽丝的文章",
			"segments": []any{
				map[string]any{"position": 1, "text": "Alice reads a book."},
				map[string]any{"position": 2, "text": "She likes it."},
			},
		},
	}})
	assertStatus(t, resp, http.StatusOK)
	today := time.Now().UTC().Format("2006-01-02")
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	resp = env.do(http.MethodPost, "/api/v1/checkins", alice.Token, map[string]any{"date": today, "learnedCount": 5})
	assertStatus(t, resp, http.StatusOK)
	// bob: wordbook 1, yesterday's check-in.
	resp = env.do(http.MethodPost, "/api/v1/wordbook/sync", bob.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "b-w1", "word": "banana", "translation": "香蕉", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodPost, "/api/v1/checkins", bob.Token, map[string]any{"date": yesterday, "learnedCount": 2})
	assertStatus(t, resp, http.StatusOK)

	// Disable bob after his data has been created (disabled users' tokens are rejected).
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", bob.User.ID), admin.Token, map[string]any{"status": "disabled"})
	assertStatus(t, resp, http.StatusOK)

	resp = env.do(http.MethodGet, "/api/v1/admin/overview", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	overview := decodeBody[adminOverviewResp](t, resp.body)
	if overview.Users.Total != 4 || overview.Users.Active != 3 || overview.Users.Pending != 0 || overview.Users.Disabled != 1 || overview.Users.Admins != 1 {
		t.Fatalf("overview users = %+v", overview.Users)
	}
	wantWords, err := env.store.CountWords(ctx)
	if err != nil {
		t.Fatalf("CountWords: %v", err)
	}
	wantGrammar, err := env.store.CountGrammar(ctx)
	if err != nil {
		t.Fatalf("CountGrammar: %v", err)
	}
	if overview.Content.Packs != 5 || overview.Content.Words != wantWords || overview.Content.Grammar != wantGrammar {
		t.Fatalf("overview content = %+v, want packs 5, words %d, grammar %d", overview.Content, wantWords, wantGrammar)
	}
	if overview.Submissions.Passages != 1 || overview.Submissions.Sentences != 2 || overview.Submissions.Wordbook != 3 {
		t.Fatalf("overview submissions = %+v", overview.Submissions)
	}
	if overview.Checkins.Total != 2 || overview.Checkins.Today != 1 {
		t.Fatalf("overview checkins = %+v", overview.Checkins)
	}
}

func TestAdminUsersManagement(t *testing.T) {
	env := newTestEnv(t, nil)
	admin := env.createAdmin("root_admin", testPassword)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")

	// Give alice some data so her stats are non-zero.
	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "a-w1", "word": "abandon", "translation": "放弃", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	syncResp, _ := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "a-p1", "kind": "sentence", "text": "Alice reads a book.", "translation": "爱丽丝读书。",
	})
	assertStatus(t, syncResp, http.StatusOK)
	resp = env.do(http.MethodPost, "/api/v1/checkins", alice.Token, map[string]any{"date": time.Now().UTC().Format("2006-01-02"), "learnedCount": 3})
	assertStatus(t, resp, http.StatusOK)

	// List all users ordered by id, with stats.
	resp = env.do(http.MethodGet, "/api/v1/admin/users", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	list := decodeBody[adminUsersResp](t, resp.body)
	if len(list.Items) != 3 || list.NextCursor != "" {
		t.Fatalf("admin users list = %d items, nextCursor=%q", len(list.Items), list.NextCursor)
	}
	root, aliceItem, bobItem := list.Items[0], list.Items[1], list.Items[2]
	if root.ID != admin.User.ID || root.Username != "root_admin" || root.Role != "admin" || root.Status != "active" {
		t.Fatalf("unexpected root item: %+v", root)
	}
	if root.Stats.Wordbook != 0 || root.Stats.Passages != 0 || root.Stats.Checkins != 0 {
		t.Fatalf("root stats = %+v, want zeros", root.Stats)
	}
	if aliceItem.ID != alice.User.ID || aliceItem.Username != "alice" || aliceItem.DisplayName != "Alice" || aliceItem.Role != "user" || aliceItem.Status != "active" || aliceItem.DailyGoal != model.DefaultDailyGoal {
		t.Fatalf("unexpected alice item: %+v", aliceItem)
	}
	if aliceItem.Stats.Wordbook != 1 || aliceItem.Stats.Passages != 1 || aliceItem.Stats.Checkins != 1 {
		t.Fatalf("alice stats = %+v", aliceItem.Stats)
	}
	if bobItem.ID != bob.User.ID || bobItem.Username != "bob" || bobItem.Stats.Wordbook != 0 {
		t.Fatalf("unexpected bob item: %+v", bobItem)
	}
	assertRFC3339(t, "user createdAt", aliceItem.CreatedAt)
	assertRFC3339(t, "user updatedAt", aliceItem.UpdatedAt)

	// Filters: status, q (username/displayName, case-insensitive, wildcard-safe).
	disabled := decodeBody[adminUsersResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"status": "disabled"}), admin.Token, nil).body)
	if len(disabled.Items) != 0 {
		t.Fatalf("status=disabled = %d items, want 0", len(disabled.Items))
	}
	byName := decodeBody[adminUsersResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"q": "ali"}), admin.Token, nil).body)
	if len(byName.Items) != 1 || byName.Items[0].ID != alice.User.ID {
		t.Fatalf("q=ali = %+v", byName.Items)
	}
	byDisplay := decodeBody[adminUsersResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"q": "BOB"}), admin.Token, nil).body)
	if len(byDisplay.Items) != 1 || byDisplay.Items[0].ID != bob.User.ID {
		t.Fatalf("q=BOB = %+v", byDisplay.Items)
	}
	wild := decodeBody[adminUsersResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"q": "%"}), admin.Token, nil).body)
	if len(wild.Items) != 0 {
		t.Fatalf("q=%% = %d items, want 0", len(wild.Items))
	}
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"status": "bogus"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"limit": "0"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"cursor": "not-a-cursor"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Cursor pagination.
	page1Resp := env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"limit": "1"}), admin.Token, nil)
	assertStatus(t, page1Resp, http.StatusOK)
	page1 := decodeBody[adminUsersResp](t, page1Resp.body)
	if len(page1.Items) != 1 || page1.Items[0].ID != admin.User.ID || page1.NextCursor == "" {
		t.Fatalf("page1 = %+v", page1)
	}
	page2Resp := env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"limit": "1", "cursor": page1.NextCursor}), admin.Token, nil)
	assertStatus(t, page2Resp, http.StatusOK)
	page2 := decodeBody[adminUsersResp](t, page2Resp.body)
	if len(page2.Items) != 1 || page2.Items[0].ID != alice.User.ID || page2.NextCursor == "" {
		t.Fatalf("page2 = %+v", page2)
	}
	page3 := decodeBody[adminUsersResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/users", map[string]string{"limit": "1", "cursor": page2.NextCursor}), admin.Token, nil).body)
	if len(page3.Items) != 1 || page3.Items[0].ID != bob.User.ID || page3.NextCursor != "" {
		t.Fatalf("page3 = %+v", page3)
	}

	// Create a user with explicit fields.
	resp = env.do(http.MethodPost, "/api/v1/admin/users", admin.Token, map[string]any{
		"username": "carol", "password": testPassword, "displayName": "Carol", "role": "admin", "status": "pending", "dailyGoal": 30,
	})
	assertStatus(t, resp, http.StatusCreated)
	carol := decodeBody[adminUserItem](t, resp.body)
	if carol.ID <= 0 || carol.Username != "carol" || carol.DisplayName != "Carol" || carol.Role != "admin" || carol.Status != "pending" || carol.DailyGoal != 30 {
		t.Fatalf("created carol = %+v", carol)
	}
	if carol.Stats.Wordbook != 0 || carol.Stats.Passages != 0 || carol.Stats.Checkins != 0 {
		t.Fatalf("carol stats = %+v, want zeros", carol.Stats)
	}
	assertRFC3339(t, "carol createdAt", carol.CreatedAt)
	assertRFC3339(t, "carol updatedAt", carol.UpdatedAt)

	// Defaults: role user, status active, dailyGoal 20, displayName = username.
	resp = env.do(http.MethodPost, "/api/v1/admin/users", admin.Token, map[string]any{"username": "dave", "password": testPassword})
	assertStatus(t, resp, http.StatusCreated)
	dave := decodeBody[adminUserItem](t, resp.body)
	if dave.Role != "user" || dave.Status != "active" || dave.DailyGoal != model.DefaultDailyGoal || dave.DisplayName != "dave" {
		t.Fatalf("created dave defaults = %+v", dave)
	}
	// Duplicate username.
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/admin/users", admin.Token, map[string]any{"username": "dave", "password": testPassword}), http.StatusConflict, "USERNAME_TAKEN")
	// Validation errors.
	badCreates := []map[string]any{
		{"username": "ab", "password": testPassword},
		{"username": "bad name", "password": testPassword},
		{"username": "eve", "password": "short"},
		{"username": "eve", "password": testPassword, "role": "owner"},
		{"username": "eve", "password": testPassword, "status": "banned"},
		{"username": "eve", "password": testPassword, "dailyGoal": 4},
		{"username": "eve", "password": testPassword, "dailyGoal": 501},
		{"username": "eve", "password": testPassword, "displayName": strings.Repeat("x", 65)},
	}
	for _, body := range badCreates {
		assertErrorCode(t, env.do(http.MethodPost, "/api/v1/admin/users", admin.Token, body), http.StatusBadRequest, "BAD_REQUEST")
	}
	assertErrorCode(t, env.doRaw(http.MethodPost, "/api/v1/admin/users", admin.Token, strings.NewReader("{")), http.StatusBadRequest, "BAD_REQUEST")

	// A pending user cannot log in until approved.
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "carol", "password": testPassword}), http.StatusForbidden, "ACCOUNT_PENDING")
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", carol.ID), admin.Token, map[string]any{"status": "active"})
	assertStatus(t, resp, http.StatusOK)
	if approved := decodeBody[adminUserItem](t, resp.body); approved.Status != "active" || approved.Role != "admin" {
		t.Fatalf("approved carol = %+v", approved)
	}
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "carol", "password": testPassword})
	assertStatus(t, resp, http.StatusOK)
	carolLogin := decodeBody[loginResponse](t, resp.body)
	if carolLogin.Token == "" || carolLogin.User.Role != "admin" || carolLogin.User.Status != "active" {
		t.Fatalf("carol login = %+v", carolLogin)
	}
	// The created admin can access the admin API.
	assertStatus(t, env.do(http.MethodGet, "/api/v1/admin/overview", carolLogin.Token, nil), http.StatusOK)

	// PATCH: display name, daily goal and password reset.
	newPassword := "{{SECRET_newpw123}}"
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", alice.User.ID), admin.Token, map[string]any{
		"displayName": "Alice W", "dailyGoal": 45, "password": newPassword,
	})
	assertStatus(t, resp, http.StatusOK)
	patched := decodeBody[adminUserItem](t, resp.body)
	if patched.DisplayName != "Alice W" || patched.DailyGoal != 45 || patched.Stats.Wordbook != 1 || patched.Stats.Passages != 1 || patched.Stats.Checkins != 1 {
		t.Fatalf("patched alice = %+v", patched)
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "alice", "password": testPassword}), http.StatusUnauthorized, "INVALID_CREDENTIALS")
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "alice", "password": newPassword})
	assertStatus(t, resp, http.StatusOK)
	aliceNew := decodeBody[loginResponse](t, resp.body)
	if aliceNew.Token == "" || aliceNew.User.DisplayName != "Alice W" || aliceNew.User.DailyGoal != 45 {
		t.Fatalf("alice login after reset = %+v", aliceNew)
	}

	// PATCH validation and unknown ids.
	for _, body := range []map[string]any{
		{"role": "boss"},
		{"status": "weird"},
		{"dailyGoal": 1},
		{"displayName": ""},
		{"displayName": strings.Repeat("x", 65)},
		{"password": "short"},
	} {
		assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/admin/users/", bob.User.ID), admin.Token, body), http.StatusBadRequest, "BAD_REQUEST")
	}
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/admin/users/999999", admin.Token, map[string]any{"displayName": "Nobody"}), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/admin/users/abc", admin.Token, map[string]any{"displayName": "Nobody"}), http.StatusBadRequest, "BAD_REQUEST")

	// Self protection: with two active admins (root_admin and carol), an admin
	// cannot change their own role or status.
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/admin/users/", admin.User.ID), admin.Token, map[string]any{"role": "user"}), http.StatusConflict, "SELF_FORBIDDEN")
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/admin/users/", admin.User.ID), admin.Token, map[string]any{"status": "disabled"}), http.StatusConflict, "SELF_FORBIDDEN")
	// Changing their own display name is allowed.
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", admin.User.ID), admin.Token, map[string]any{"displayName": "Root Admin"})
	assertStatus(t, resp, http.StatusOK)
	if self := decodeBody[adminUserItem](t, resp.body); self.DisplayName != "Root Admin" || self.Role != "admin" {
		t.Fatalf("self display name patch = %+v", self)
	}
	// Demoting carol (a different admin) is allowed while two active admins exist.
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", carol.ID), admin.Token, map[string]any{"role": "user"})
	assertStatus(t, resp, http.StatusOK)
	if demoted := decodeBody[adminUserItem](t, resp.body); demoted.Role != "user" {
		t.Fatalf("demoted carol = %+v", demoted)
	}
	// root_admin is now the last active admin: demoting or disabling it is refused.
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/admin/users/", admin.User.ID), admin.Token, map[string]any{"role": "user"}), http.StatusConflict, "LAST_ADMIN")
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/admin/users/", admin.User.ID), admin.Token, map[string]any{"status": "disabled"}), http.StatusConflict, "LAST_ADMIN")
	// Deleting yourself is refused.
	assertErrorCode(t, env.do(http.MethodDelete, idPath("/api/v1/admin/users/", admin.User.ID), admin.Token, nil), http.StatusConflict, "SELF_FORBIDDEN")

	// Deleting another admin is allowed while more than one admin exists.
	resp = env.do(http.MethodPatch, idPath("/api/v1/admin/users/", bob.User.ID), admin.Token, map[string]any{"role": "admin"})
	assertStatus(t, resp, http.StatusOK)
	resp = env.do(http.MethodDelete, idPath("/api/v1/admin/users/", bob.User.ID), admin.Token, nil)
	assertStatus(t, resp, http.StatusNoContent)
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "bob", "password": testPassword}), http.StatusUnauthorized, "INVALID_CREDENTIALS")
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", bob.Token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	// Unknown / malformed delete ids.
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/users/999999", admin.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/users/abc", admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// The list no longer contains bob and alice's stats are intact.
	finalList := decodeBody[adminUsersResp](t, env.do(http.MethodGet, "/api/v1/admin/users", admin.Token, nil).body)
	for _, item := range finalList.Items {
		if item.ID == bob.User.ID {
			t.Fatalf("deleted user still listed: %+v", item)
		}
		if item.ID == alice.User.ID && (item.Stats.Wordbook != 1 || item.Stats.Passages != 1 || item.Stats.Checkins != 1) {
			t.Fatalf("alice stats changed after deleting bob: %+v", item.Stats)
		}
	}
}

func TestAdminUserDeleteCascadeAndIsolation(t *testing.T) {
	env := newTestEnv(t, nil)
	admin := env.createAdmin("root_admin", testPassword)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")

	// Alice's data.
	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "a-w1", "word": "abandon", "translation": "放弃", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	aliceWbSync := decodeBody[wordbookSyncResponse](t, resp.body)
	if len(aliceWbSync.Items) != 1 {
		t.Fatalf("alice wordbook sync = %+v", aliceWbSync)
	}
	aliceWbID := aliceWbSync.Items[0].ID

	alicePassageResp, alicePassageSync := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "a-p1", "kind": "sentence", "text": "Alice keeps a secret.", "translation": "爱丽丝保守一个秘密。",
	})
	assertStatus(t, alicePassageResp, http.StatusOK)
	alicePassageID := alicePassageSync.Items[0].ID
	if alicePassageID <= 0 {
		t.Fatalf("alice passage not created: %+v", alicePassageSync)
	}
	ids := env.wordIDs("abandon")
	if len(ids["abandon"]) == 0 {
		t.Fatalf("seed word abandon not found")
	}
	resp = env.do(http.MethodPost, "/api/v1/progress/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"wordId": ids["abandon"][0], "state": "learning", "dueAt": time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)},
	}})
	assertStatus(t, resp, http.StatusOK)
	today := time.Now().UTC().Format("2006-01-02")
	resp = env.do(http.MethodPost, "/api/v1/checkins", alice.Token, map[string]any{"date": today, "learnedCount": 4})
	assertStatus(t, resp, http.StatusOK)

	// Bob's data.
	resp = env.do(http.MethodPost, "/api/v1/wordbook/sync", bob.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "b-w1", "word": "ability", "translation": "能力", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	bobPassageResp, bobPassageSync := env.syncPassages(bob.Token, map[string]any{
		"collectWords": false, "clientId": "b-p1", "kind": "sentence", "text": "Bob keeps a secret too.", "translation": "鲍勃也保守一个秘密。",
	})
	assertStatus(t, bobPassageResp, http.StatusOK)
	bobPassageID := bobPassageSync.Items[0].ID
	resp = env.do(http.MethodPost, "/api/v1/checkins", bob.Token, map[string]any{"date": today, "learnedCount": 2})
	assertStatus(t, resp, http.StatusOK)

	// Isolation: each user only sees their own data.
	bobPassages := decodeBody[passageListResp](t, env.do(http.MethodGet, "/api/v1/passages", bob.Token, nil).body)
	if len(bobPassages.Items) != 1 || bobPassages.Items[0].ID != bobPassageID {
		t.Fatalf("bob passages = %+v", bobPassages.Items)
	}
	bobWordbook := decodeBody[wordbookListResponse](t, env.do(http.MethodGet, "/api/v1/wordbook", bob.Token, nil).body)
	if len(bobWordbook.Items) != 1 || bobWordbook.Items[0].Word != "ability" {
		t.Fatalf("bob wordbook = %+v", bobWordbook.Items)
	}
	bobProgress := decodeBody[progressListResponse](t, env.do(http.MethodGet, "/api/v1/progress", bob.Token, nil).body)
	if len(bobProgress.Items) != 0 {
		t.Fatalf("bob progress = %+v", bobProgress.Items)
	}
	bobCheckins := decodeBody[struct {
		Items []model.Checkin `json:"items"`
	}](t, env.do(http.MethodGet, "/api/v1/checkins", bob.Token, nil).body)
	if len(bobCheckins.Items) != 1 || bobCheckins.Items[0].LearnedCount != 2 {
		t.Fatalf("bob checkins = %+v", bobCheckins.Items)
	}
	bobStats := decodeBody[model.StatsSummary](t, env.do(http.MethodGet, "/api/v1/stats/summary", bob.Token, nil).body)
	if bobStats.TotalLearned != 0 || bobStats.Today.Learned != 2 {
		t.Fatalf("bob stats = %+v", bobStats)
	}
	bobExamples := decodeBody[examplesResp](t, env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": "secret"}), bob.Token, nil).body)
	if len(bobExamples.Items) != 1 || bobExamples.Items[0].PassageID != bobPassageID {
		t.Fatalf("bob examples = %+v", bobExamples.Items)
	}
	aliceExamples := decodeBody[examplesResp](t, env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": "secret"}), alice.Token, nil).body)
	if len(aliceExamples.Items) != 1 || aliceExamples.Items[0].PassageID != alicePassageID {
		t.Fatalf("alice examples = %+v", aliceExamples.Items)
	}
	// Bob cannot read or modify alice's records.
	assertErrorCode(t, env.do(http.MethodGet, idPath("/api/v1/passages/", alicePassageID), bob.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodPatch, idPath("/api/v1/wordbook/", aliceWbID), bob.Token, map[string]any{"status": "mastered"}), http.StatusNotFound, "NOT_FOUND")

	// The admin sees both users' data.
	adminPassages := decodeBody[adminPassagesResp](t, env.do(http.MethodGet, "/api/v1/admin/passages", admin.Token, nil).body)
	if len(adminPassages.Items) != 2 {
		t.Fatalf("admin passages = %d, want 2", len(adminPassages.Items))
	}
	adminWordbook := decodeBody[adminWordbookResp](t, env.do(http.MethodGet, "/api/v1/admin/wordbook", admin.Token, nil).body)
	if len(adminWordbook.Items) != 2 {
		t.Fatalf("admin wordbook = %d, want 2", len(adminWordbook.Items))
	}

	// Deleting bob removes all of his data and leaves alice untouched.
	resp = env.do(http.MethodDelete, idPath("/api/v1/admin/users/", bob.User.ID), admin.Token, nil)
	assertStatus(t, resp, http.StatusNoContent)
	adminPassages = decodeBody[adminPassagesResp](t, env.do(http.MethodGet, "/api/v1/admin/passages", admin.Token, nil).body)
	if len(adminPassages.Items) != 1 || adminPassages.Items[0].UserID != alice.User.ID {
		t.Fatalf("admin passages after delete = %+v", adminPassages.Items)
	}
	adminWordbook = decodeBody[adminWordbookResp](t, env.do(http.MethodGet, "/api/v1/admin/wordbook", admin.Token, nil).body)
	if len(adminWordbook.Items) != 1 || adminWordbook.Items[0].UserID != alice.User.ID {
		t.Fatalf("admin wordbook after delete = %+v", adminWordbook.Items)
	}
	alicePassages := decodeBody[passageListResp](t, env.do(http.MethodGet, "/api/v1/passages", alice.Token, nil).body)
	if len(alicePassages.Items) != 1 || alicePassages.Items[0].ID != alicePassageID {
		t.Fatalf("alice passages after bob delete = %+v", alicePassages.Items)
	}
	aliceWordbook := decodeBody[wordbookListResponse](t, env.do(http.MethodGet, "/api/v1/wordbook", alice.Token, nil).body)
	if len(aliceWordbook.Items) != 1 || aliceWordbook.Items[0].Word != "abandon" {
		t.Fatalf("alice wordbook after bob delete = %+v", aliceWordbook.Items)
	}
	aliceProgress := decodeBody[progressListResponse](t, env.do(http.MethodGet, "/api/v1/progress", alice.Token, nil).body)
	if len(aliceProgress.Items) != 1 {
		t.Fatalf("alice progress after bob delete = %+v", aliceProgress.Items)
	}
	aliceCheckins := decodeBody[struct {
		Items []model.Checkin `json:"items"`
	}](t, env.do(http.MethodGet, "/api/v1/checkins", alice.Token, nil).body)
	if len(aliceCheckins.Items) != 1 || aliceCheckins.Items[0].LearnedCount != 4 {
		t.Fatalf("alice checkins after bob delete = %+v", aliceCheckins.Items)
	}
	aliceExamples = decodeBody[examplesResp](t, env.do(http.MethodGet, withQuery("/api/v1/examples", map[string]string{"word": "secret"}), alice.Token, nil).body)
	if len(aliceExamples.Items) != 1 || aliceExamples.Items[0].PassageID != alicePassageID {
		t.Fatalf("alice examples after bob delete = %+v", aliceExamples.Items)
	}
	// bob's old token is rejected.
	assertErrorCode(t, env.do(http.MethodGet, "/api/v1/me", bob.Token, nil), http.StatusUnauthorized, "UNAUTHORIZED")
}

func TestAdminSubmissionsManagement(t *testing.T) {
	env := newTestEnv(t, nil)
	admin := env.createAdmin("root_admin", testPassword)
	alice := env.register("alice", "Alice")
	bob := env.register("bob", "Bob")

	// Alice: a sentence passage and a wordbook entry.
	alicePassageResp, alicePassageSync := env.syncPassages(alice.Token, map[string]any{
		"collectWords": false, "clientId": "a-p1", "kind": "sentence", "text": "Alice keeps a secret.", "translation": "爱丽丝保守一个秘密。",
		"sourceUrl": "https://example.com/alice",
	})
	assertStatus(t, alicePassageResp, http.StatusOK)
	alicePassageID := alicePassageSync.Items[0].ID
	resp := env.do(http.MethodPost, "/api/v1/wordbook/sync", alice.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "a-w1", "word": "abandon", "translation": "放弃", "phonetic": "/əˈbændən/", "context": "They abandon it.", "sourceUrl": "https://example.com/alice", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	aliceWbSync := decodeBody[wordbookSyncResponse](t, resp.body)
	aliceWbID := aliceWbSync.Items[0].ID

	// Bob: an article passage with two sentences and a wordbook entry.
	bobPassageResp, bobPassageSync := env.syncPassages(bob.Token, map[string]any{
		"collectWords": false, "clientId": "b-p1", "kind": "article", "title": "Bob Article", "sourceUrl": "https://example.com/bob",
		"segments": []any{
			sentenceInput("Bob first sentence.", "鲍勃的第一句。"),
			sentenceInput("Bob second sentence.", "鲍勃的第二句。"),
		},
	})
	assertStatus(t, bobPassageResp, http.StatusOK)
	bobPassageID := bobPassageSync.Items[0].ID
	resp = env.do(http.MethodPost, "/api/v1/wordbook/sync", bob.Token, map[string]any{"items": []any{
		map[string]any{"clientId": "b-w1", "word": "ability", "translation": "能力", "source": "extension"},
	}})
	assertStatus(t, resp, http.StatusOK)
	bobWbSync := decodeBody[wordbookSyncResponse](t, resp.body)
	bobWbID := bobWbSync.Items[0].ID

	// Passages: all users, newest id first.
	resp = env.do(http.MethodGet, "/api/v1/admin/passages", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	passages := decodeBody[adminPassagesResp](t, resp.body)
	if len(passages.Items) != 2 || passages.NextCursor != "" {
		t.Fatalf("admin passages = %d items, nextCursor=%q", len(passages.Items), passages.NextCursor)
	}
	bobItem, aliceItem := passages.Items[0], passages.Items[1]
	if bobItem.ID != bobPassageID || bobItem.UserID != bob.User.ID || bobItem.Username != "bob" || bobItem.Kind != "article" ||
		bobItem.Title != "Bob Article" || bobItem.SourceURL != "https://example.com/bob" ||
		bobItem.SentenceCount != 2 || bobItem.WordCount <= 0 || !strings.Contains(bobItem.Preview, "Bob first sentence") {
		t.Fatalf("unexpected bob admin passage: %+v", bobItem)
	}
	assertRFC3339(t, "passage createdAt", bobItem.CreatedAt)
	assertRFC3339(t, "passage updatedAt", bobItem.UpdatedAt)
	if aliceItem.ID != alicePassageID || aliceItem.UserID != alice.User.ID || aliceItem.Username != "alice" ||
		aliceItem.Kind != "sentence" || aliceItem.SourceURL != "https://example.com/alice" ||
		aliceItem.SentenceCount != 1 || !strings.Contains(aliceItem.Preview, "Alice keeps a secret") {
		t.Fatalf("unexpected alice admin passage: %+v", aliceItem)
	}

	// Filters.
	aliceOnly := decodeBody[adminPassagesResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"userId": strconv.FormatInt(alice.User.ID, 10)}), admin.Token, nil).body)
	if len(aliceOnly.Items) != 1 || aliceOnly.Items[0].ID != alicePassageID {
		t.Fatalf("userId=alice = %+v", aliceOnly.Items)
	}
	unknownUser := decodeBody[adminPassagesResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"userId": "999999"}), admin.Token, nil).body)
	if len(unknownUser.Items) != 0 {
		t.Fatalf("userId=999999 = %+v", unknownUser.Items)
	}
	articles := decodeBody[adminPassagesResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"kind": "article"}), admin.Token, nil).body)
	if len(articles.Items) != 1 || articles.Items[0].ID != bobPassageID {
		t.Fatalf("kind=article = %+v", articles.Items)
	}
	sentencesOnly := decodeBody[adminPassagesResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"kind": "sentence"}), admin.Token, nil).body)
	if len(sentencesOnly.Items) != 1 || sentencesOnly.Items[0].ID != alicePassageID {
		t.Fatalf("kind=sentence = %+v", sentencesOnly.Items)
	}
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"kind": "bogus"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"userId": "abc"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"limit": "0"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"cursor": "bad"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Cursor pagination (newest first).
	page1Resp := env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"limit": "1"}), admin.Token, nil)
	assertStatus(t, page1Resp, http.StatusOK)
	page1 := decodeBody[adminPassagesResp](t, page1Resp.body)
	if len(page1.Items) != 1 || page1.Items[0].ID != bobPassageID || page1.NextCursor == "" {
		t.Fatalf("passages page1 = %+v", page1)
	}
	page2Resp := env.do(http.MethodGet, withQuery("/api/v1/admin/passages", map[string]string{"limit": "1", "cursor": page1.NextCursor}), admin.Token, nil)
	assertStatus(t, page2Resp, http.StatusOK)
	page2 := decodeBody[adminPassagesResp](t, page2Resp.body)
	if len(page2.Items) != 1 || page2.Items[0].ID != alicePassageID || page2.NextCursor != "" {
		t.Fatalf("passages page2 = %+v", page2)
	}

	// Delete alice's passage: sentences and sentence_words go with it.
	resp = env.do(http.MethodDelete, idPath("/api/v1/admin/passages/", alicePassageID), admin.Token, nil)
	assertStatus(t, resp, http.StatusNoContent)
	alicePassages := decodeBody[passageListResp](t, env.do(http.MethodGet, "/api/v1/passages", alice.Token, nil).body)
	if len(alicePassages.Items) != 0 {
		t.Fatalf("alice passages after delete = %+v", alicePassages.Items)
	}
	remaining := decodeBody[adminPassagesResp](t, env.do(http.MethodGet, "/api/v1/admin/passages", admin.Token, nil).body)
	if len(remaining.Items) != 1 || remaining.Items[0].ID != bobPassageID {
		t.Fatalf("admin passages after delete = %+v", remaining.Items)
	}
	var n int
	if err := env.store.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sentences WHERE passage_id = ?`, alicePassageID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sentences for the deleted passage = %d, %v", n, err)
	}
	if err := env.store.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sentence_words WHERE sentence_id NOT IN (SELECT id FROM sentences)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("orphan sentence_words = %d, %v", n, err)
	}
	// Bob's passage is untouched.
	assertStatus(t, env.do(http.MethodGet, idPath("/api/v1/passages/", bobPassageID), bob.Token, nil), http.StatusOK)
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/passages/999999", admin.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/passages/abc", admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// Wordbook: all users, newest id first.
	resp = env.do(http.MethodGet, "/api/v1/admin/wordbook", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	wb := decodeBody[adminWordbookResp](t, resp.body)
	if len(wb.Items) != 2 || wb.NextCursor != "" {
		t.Fatalf("admin wordbook = %d items, nextCursor=%q", len(wb.Items), wb.NextCursor)
	}
	bobWb, aliceWb := wb.Items[0], wb.Items[1]
	if bobWb.ID != bobWbID || bobWb.UserID != bob.User.ID || bobWb.Username != "bob" || bobWb.Word != "ability" ||
		bobWb.Translation != "能力" || bobWb.Source != "extension" || bobWb.Status != "new" {
		t.Fatalf("unexpected bob admin wordbook item: %+v", bobWb)
	}
	assertRFC3339(t, "wordbook createdAt", bobWb.CreatedAt)
	assertRFC3339(t, "wordbook updatedAt", bobWb.UpdatedAt)
	if aliceWb.ID != aliceWbID || aliceWb.UserID != alice.User.ID || aliceWb.Username != "alice" || aliceWb.Word != "abandon" ||
		aliceWb.Translation != "放弃" || aliceWb.Phonetic != "/əˈbændən/" || aliceWb.Context != "They abandon it." ||
		aliceWb.SourceURL != "https://example.com/alice" {
		t.Fatalf("unexpected alice admin wordbook item: %+v", aliceWb)
	}
	aliceWbOnly := decodeBody[adminWordbookResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"userId": strconv.FormatInt(alice.User.ID, 10)}), admin.Token, nil).body)
	if len(aliceWbOnly.Items) != 1 || aliceWbOnly.Items[0].ID != aliceWbID {
		t.Fatalf("wordbook userId filter = %+v", aliceWbOnly.Items)
	}
	byWord := decodeBody[adminWordbookResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"q": "abil"}), admin.Token, nil).body)
	if len(byWord.Items) != 1 || byWord.Items[0].Word != "ability" {
		t.Fatalf("wordbook q=abil = %+v", byWord.Items)
	}
	byTranslation := decodeBody[adminWordbookResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"q": "放弃"}), admin.Token, nil).body)
	if len(byTranslation.Items) != 1 || byTranslation.Items[0].Word != "abandon" {
		t.Fatalf("wordbook q=放弃 = %+v", byTranslation.Items)
	}
	wild := decodeBody[adminWordbookResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"q": "%"}), admin.Token, nil).body)
	if len(wild.Items) != 0 {
		t.Fatalf("wordbook q=%% = %+v", wild.Items)
	}
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"userId": "abc"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"limit": "0"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	wbPage1Resp := env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"limit": "1"}), admin.Token, nil)
	assertStatus(t, wbPage1Resp, http.StatusOK)
	wbPage1 := decodeBody[adminWordbookResp](t, wbPage1Resp.body)
	if len(wbPage1.Items) != 1 || wbPage1.Items[0].ID != bobWbID || wbPage1.NextCursor == "" {
		t.Fatalf("wordbook page1 = %+v", wbPage1)
	}
	wbPage2Resp := env.do(http.MethodGet, withQuery("/api/v1/admin/wordbook", map[string]string{"limit": "1", "cursor": wbPage1.NextCursor}), admin.Token, nil)
	assertStatus(t, wbPage2Resp, http.StatusOK)
	wbPage2 := decodeBody[adminWordbookResp](t, wbPage2Resp.body)
	if len(wbPage2.Items) != 1 || wbPage2.Items[0].ID != aliceWbID || wbPage2.NextCursor != "" {
		t.Fatalf("wordbook page2 = %+v", wbPage2)
	}

	// Delete alice's wordbook entry; bob's stays.
	resp = env.do(http.MethodDelete, idPath("/api/v1/admin/wordbook/", aliceWbID), admin.Token, nil)
	assertStatus(t, resp, http.StatusNoContent)
	aliceWordbook := decodeBody[wordbookListResponse](t, env.do(http.MethodGet, "/api/v1/wordbook", alice.Token, nil).body)
	if len(aliceWordbook.Items) != 0 {
		t.Fatalf("alice wordbook after delete = %+v", aliceWordbook.Items)
	}
	remainingWb := decodeBody[adminWordbookResp](t, env.do(http.MethodGet, "/api/v1/admin/wordbook", admin.Token, nil).body)
	if len(remainingWb.Items) != 1 || remainingWb.Items[0].ID != bobWbID {
		t.Fatalf("admin wordbook after delete = %+v", remainingWb.Items)
	}
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/wordbook/999999", admin.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/wordbook/abc", admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
}

func TestAdminContentManagement(t *testing.T) {
	env := newTestEnv(t, nil)
	admin := env.createAdmin("root_admin", testPassword)
	alice := env.register("alice", "Alice")
	version := seedVersion(t)
	primaryVersion := func() string {
		t.Helper()
		manifest := decodeBody[manifestResponse](t, env.do(http.MethodGet, "/api/v1/content/manifest", alice.Token, nil).body)
		for _, p := range manifest.Packs {
			if p.Code == "primary" {
				return p.Version
			}
		}
		t.Fatalf("primary pack missing from manifest")
		return ""
	}
	grammarVersion := func() string {
		t.Helper()
		manifest := decodeBody[manifestResponse](t, env.do(http.MethodGet, "/api/v1/content/manifest", alice.Token, nil).body)
		return manifest.GrammarVersion
	}

	// ---- packs ----
	resp := env.do(http.MethodGet, "/api/v1/admin/packs", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	packs := decodeBody[adminPacksResp](t, resp.body)
	if len(packs.Items) != 5 {
		t.Fatalf("admin packs = %d, want 5", len(packs.Items))
	}
	primary := packs.Items[0]
	if primary.Code != "primary" || primary.SortOrder != 1 || primary.WordCount != 50 || primary.Version != version {
		t.Fatalf("unexpected primary pack: %+v", primary)
	}
	assertRFC3339(t, "pack updatedAt", primary.UpdatedAt)

	// ---- words: list, filter, paginate ----
	resp = env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"pack": "primary", "limit": "5"}), admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	wordPage := decodeBody[adminWordsResp](t, resp.body)
	if len(wordPage.Items) != 5 || wordPage.NextCursor == "" {
		t.Fatalf("admin words page = %d items, nextCursor=%q", len(wordPage.Items), wordPage.NextCursor)
	}
	for _, w := range wordPage.Items {
		if w.PackCode != "primary" || w.Source != model.SourceSeed || w.ID <= 0 || len(w.Definitions) == 0 {
			t.Fatalf("unexpected seed word: %+v", w)
		}
		assertRFC3339(t, "word updatedAt", w.UpdatedAt)
	}
	nextWordPage := decodeBody[adminWordsResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"pack": "primary", "limit": "5", "cursor": wordPage.NextCursor}), admin.Token, nil).body)
	if len(nextWordPage.Items) != 5 || nextWordPage.Items[0].ID == wordPage.Items[0].ID {
		t.Fatalf("admin words second page = %+v", nextWordPage.Items)
	}
	search := decodeBody[adminWordsResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"pack": "primary", "q": "apple"}), admin.Token, nil).body)
	if len(search.Items) == 0 {
		t.Fatalf("admin words q=apple returned nothing")
	}
	for _, w := range search.Items {
		if !strings.Contains(strings.ToLower(w.Headword), "apple") {
			t.Fatalf("q=apple matched %q", w.Headword)
		}
	}
	emptyPack := decodeBody[adminWordsResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"pack": "missing"}), admin.Token, nil).body)
	if len(emptyPack.Items) != 0 {
		t.Fatalf("pack=missing = %+v", emptyPack.Items)
	}
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"limit": "0"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"cursor": "bad"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// ---- words: create ----
	newWord := map[string]any{
		"packCode": "primary", "headword": "zzztest", "phoneticUk": "/z/", "phoneticUs": "/z/", "partOfSpeech": "n.",
		"definitions": []any{map[string]any{"pos": "n.", "meaning": "测试词", "example": "A zzztest.", "exampleZh": "一个测试词。"}},
		"phrases":     []any{},
		"tags":        []any{"test"},
		"difficulty":  2,
		"audioUrl":    "",
	}
	resp = env.do(http.MethodPost, "/api/v1/admin/words", admin.Token, newWord)
	assertStatus(t, resp, http.StatusCreated)
	createdWord := decodeBody[adminWordItem](t, resp.body)
	if createdWord.ID <= 0 || createdWord.PackCode != "primary" || createdWord.Headword != "zzztest" ||
		createdWord.Source != model.SourceAdmin || createdWord.Version != version || createdWord.Difficulty != 2 ||
		len(createdWord.Definitions) != 1 || createdWord.Definitions[0].Meaning != "测试词" {
		t.Fatalf("created word = %+v", createdWord)
	}
	assertRFC3339(t, "created word updatedAt", createdWord.UpdatedAt)
	wordID := createdWord.ID

	// The new word is visible through the public API and the manifest.
	resp = env.do(http.MethodGet, idPath("/api/v1/words/", wordID), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	publicWord := decodeBody[model.Word](t, resp.body)
	if publicWord.Headword != "zzztest" || publicWord.PackCode != "primary" {
		t.Fatalf("public word = %+v", publicWord)
	}
	if strings.Contains(string(resp.body), `"source"`) {
		t.Fatalf("public word response must not expose source: %s", resp.body)
	}
	packWords := decodeBody[wordsPage](t, env.do(http.MethodGet, withQuery("/api/v1/packs/primary/words", map[string]string{"limit": "200"}), alice.Token, nil).body)
	foundWord := false
	for _, w := range packWords.Items {
		if w.ID == wordID {
			foundWord = true
		}
	}
	if !foundWord {
		t.Fatalf("created word missing from the public pack word list")
	}
	primaryCount := func() int {
		manifest := decodeBody[manifestResponse](t, env.do(http.MethodGet, "/api/v1/content/manifest", alice.Token, nil).body)
		for _, p := range manifest.Packs {
			if p.Code == "primary" {
				return p.WordCount
			}
		}
		t.Fatalf("primary pack missing from manifest")
		return 0
	}
	if got := primaryCount(); got != 51 {
		t.Fatalf("manifest primary wordCount after create = %d, want 51", got)
	}
	// The pack version changes so clients that already downloaded the pack
	// download it again and receive the new word.
	if got := primaryVersion(); got == version {
		t.Errorf("primary pack version = %q after an admin created a word, want a change from %q", got, version)
	}
	adminSearch := decodeBody[adminWordsResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"pack": "primary", "q": "zzztest"}), admin.Token, nil).body)
	if len(adminSearch.Items) != 1 || adminSearch.Items[0].ID != wordID || adminSearch.Items[0].Source != model.SourceAdmin {
		t.Fatalf("admin search for the new word = %+v", adminSearch.Items)
	}

	// Duplicate key conflicts.
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/admin/words", admin.Token, newWord), http.StatusConflict, "CONFLICT")

	// Create validation.
	badWords := []map[string]any{
		{"packCode": "primary", "headword": "", "definitions": []any{map[string]any{"pos": "n.", "meaning": "x"}}},
		{"packCode": "", "headword": "eve", "definitions": []any{map[string]any{"pos": "n.", "meaning": "x"}}},
		{"packCode": "nope", "headword": "eve", "definitions": []any{map[string]any{"pos": "n.", "meaning": "x"}}},
		{"packCode": "primary", "headword": "eve", "definitions": []any{}},
		{"packCode": "primary", "headword": "eve", "definitions": []any{map[string]any{"pos": "n.", "meaning": ""}}},
		{"packCode": "primary", "headword": "eve", "definitions": []any{map[string]any{"pos": "n.", "meaning": "x"}}, "difficulty": 6},
		{"packCode": "primary", "headword": "eve", "definitions": []any{map[string]any{"pos": "n.", "meaning": "x"}}, "difficulty": 0},
		{"packCode": "primary", "headword": "eve", "definitions": []any{map[string]any{"pos": "n.", "meaning": "x"}}, "difficulty": -1},
		{"packCode": "primary", "headword": strings.Repeat("x", 201), "definitions": []any{map[string]any{"pos": "n.", "meaning": "x"}}},
	}
	for _, body := range badWords {
		assertErrorCode(t, env.do(http.MethodPost, "/api/v1/admin/words", admin.Token, body), http.StatusBadRequest, "BAD_REQUEST")
	}
	assertErrorCode(t, env.doRaw(http.MethodPost, "/api/v1/admin/words", admin.Token, strings.NewReader("{")), http.StatusBadRequest, "BAD_REQUEST")

	// ---- words: update ----
	updateWord := map[string]any{
		"packCode": "primary", "headword": "zzztest2", "phoneticUk": "/z2/", "phoneticUs": "/z/", "partOfSpeech": "n.",
		"definitions": []any{map[string]any{"pos": "n.", "meaning": "测试词（更新）"}},
		"phrases":     []any{},
		"tags":        []any{"test", "updated"},
		"difficulty":  4,
		"audioUrl":    "",
	}
	resp = env.do(http.MethodPut, idPath("/api/v1/admin/words/", wordID), admin.Token, updateWord)
	assertStatus(t, resp, http.StatusOK)
	updatedWord := decodeBody[adminWordItem](t, resp.body)
	if updatedWord.ID != wordID || updatedWord.Headword != "zzztest2" || updatedWord.Difficulty != 4 ||
		updatedWord.Definitions[0].Meaning != "测试词（更新）" || updatedWord.Source != model.SourceAdmin || updatedWord.Version != version {
		t.Fatalf("updated word = %+v", updatedWord)
	}
	resp = env.do(http.MethodGet, idPath("/api/v1/words/", wordID), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := decodeBody[model.Word](t, resp.body); got.Headword != "zzztest2" || got.Difficulty != 4 {
		t.Fatalf("public word after update = %+v", got)
	}
	assertErrorCode(t, env.do(http.MethodPut, "/api/v1/admin/words/999999", admin.Token, updateWord), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodPut, "/api/v1/admin/words/abc", admin.Token, updateWord), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPut, idPath("/api/v1/admin/words/", wordID), admin.Token, map[string]any{
		"packCode": "primary", "headword": "zzztest2", "definitions": []any{},
	}), http.StatusBadRequest, "BAD_REQUEST")

	// ---- words: soft delete, public hiding, restore ----
	resp = env.do(http.MethodDelete, idPath("/api/v1/admin/words/", wordID), admin.Token, nil)
	assertStatus(t, resp, http.StatusNoContent)
	assertErrorCode(t, env.do(http.MethodGet, idPath("/api/v1/words/", wordID), alice.Token, nil), http.StatusNotFound, "NOT_FOUND")
	packWords = decodeBody[wordsPage](t, env.do(http.MethodGet, withQuery("/api/v1/packs/primary/words", map[string]string{"limit": "200"}), alice.Token, nil).body)
	for _, w := range packWords.Items {
		if w.ID == wordID {
			t.Fatalf("soft-deleted word still in the public pack word list")
		}
	}
	if got := primaryCount(); got != 50 {
		t.Fatalf("manifest primary wordCount after delete = %d, want 50", got)
	}
	hiddenSearch := decodeBody[adminWordsResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/words", map[string]string{"pack": "primary", "q": "zzztest2"}), admin.Token, nil).body)
	if len(hiddenSearch.Items) != 0 {
		t.Fatalf("soft-deleted word still in the admin list: %+v", hiddenSearch.Items)
	}
	// Re-creating the same key restores the row (same id).
	resp = env.do(http.MethodPost, "/api/v1/admin/words", admin.Token, updateWord)
	assertStatus(t, resp, http.StatusCreated)
	restoredWord := decodeBody[adminWordItem](t, resp.body)
	if restoredWord.ID != wordID || restoredWord.Headword != "zzztest2" || restoredWord.Source != model.SourceAdmin {
		t.Fatalf("restored word = %+v", restoredWord)
	}
	assertStatus(t, env.do(http.MethodGet, idPath("/api/v1/words/", wordID), alice.Token, nil), http.StatusOK)
	if got := primaryCount(); got != 51 {
		t.Fatalf("manifest primary wordCount after restore = %d, want 51", got)
	}
	// Renaming another word into the restored key conflicts.
	resp = env.do(http.MethodPost, "/api/v1/admin/words", admin.Token, map[string]any{
		"packCode": "primary", "headword": "zzzother", "partOfSpeech": "n.", "difficulty": 1,
		"definitions": []any{map[string]any{"pos": "n.", "meaning": "另一个测试词"}},
	})
	assertStatus(t, resp, http.StatusCreated)
	otherWord := decodeBody[adminWordItem](t, resp.body)
	conflictUpdate := map[string]any{
		"packCode": "primary", "headword": "zzztest2", "partOfSpeech": "n.", "difficulty": 1,
		"definitions": []any{map[string]any{"pos": "n.", "meaning": "冲突"}},
	}
	assertErrorCode(t, env.do(http.MethodPut, idPath("/api/v1/admin/words/", otherWord.ID), admin.Token, conflictUpdate), http.StatusConflict, "CONFLICT")
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/words/999999", admin.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/words/abc", admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// ---- grammar: list, filter, paginate ----
	resp = env.do(http.MethodGet, withQuery("/api/v1/admin/grammar", map[string]string{"level": "primary", "limit": "5"}), admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	grammarPage := decodeBody[adminGrammarListResp](t, resp.body)
	if len(grammarPage.Items) != 5 || grammarPage.NextCursor == "" {
		t.Fatalf("admin grammar page = %d items, nextCursor=%q", len(grammarPage.Items), grammarPage.NextCursor)
	}
	for _, g := range grammarPage.Items {
		if g.Level != "primary" || g.Source != model.SourceSeed || g.ID <= 0 || g.Title == "" || g.Summary == "" {
			t.Fatalf("unexpected seed grammar summary: %+v", g)
		}
		assertRFC3339(t, "grammar updatedAt", g.UpdatedAt)
	}
	grammarNext := decodeBody[adminGrammarListResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/grammar", map[string]string{"level": "primary", "limit": "5", "cursor": grammarPage.NextCursor}), admin.Token, nil).body)
	if len(grammarNext.Items) != 2 || grammarNext.NextCursor != "" {
		t.Fatalf("admin grammar second page = %d items, nextCursor=%q", len(grammarNext.Items), grammarNext.NextCursor)
	}
	grammarSearch := decodeBody[adminGrammarListResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/grammar", map[string]string{"q": "一般现在时"}), admin.Token, nil).body)
	if len(grammarSearch.Items) == 0 || grammarSearch.Items[0].Title != "一般现在时" {
		t.Fatalf("admin grammar q=一般现在时 = %+v", grammarSearch.Items)
	}
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/grammar", map[string]string{"level": "unknown"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodGet, withQuery("/api/v1/admin/grammar", map[string]string{"cursor": "bad"}), admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")

	// ---- grammar: create ----
	newGrammar := map[string]any{
		"level": "primary", "title": "zzz测试语法", "summary": "测试摘要",
		"sections": []any{map[string]any{"heading": "用法", "body": "这是用法说明。"}},
		"examples": []any{map[string]any{"en": "This is a test.", "zh": "这是一个测试。"}},
		"tips":     []any{"提示一"},
	}
	resp = env.do(http.MethodPost, "/api/v1/admin/grammar", admin.Token, newGrammar)
	assertStatus(t, resp, http.StatusCreated)
	createdGrammar := decodeBody[adminGrammarItem](t, resp.body)
	if createdGrammar.ID <= 0 || createdGrammar.Level != "primary" || createdGrammar.Title != "zzz测试语法" ||
		createdGrammar.Source != model.SourceAdmin || len(createdGrammar.Sections) != 1 || len(createdGrammar.Examples) != 1 ||
		len(createdGrammar.Tips) != 1 || createdGrammar.Sections[0].Heading != "用法" {
		t.Fatalf("created grammar = %+v", createdGrammar)
	}
	assertRFC3339(t, "created grammar updatedAt", createdGrammar.UpdatedAt)
	grammarID := createdGrammar.ID

	// Public grammar list/detail and manifest include the new point.
	publicGrammar := decodeBody[struct {
		Items []struct {
			ID    int64  `json:"id"`
			Level string `json:"level"`
			Title string `json:"title"`
		} `json:"items"`
	}](t, env.do(http.MethodGet, withQuery("/api/v1/grammar", map[string]string{"level": "primary", "limit": "100"}), alice.Token, nil).body)
	foundGrammar := false
	for _, g := range publicGrammar.Items {
		if g.ID == grammarID {
			foundGrammar = true
		}
	}
	if !foundGrammar {
		t.Fatalf("created grammar missing from the public list")
	}
	resp = env.do(http.MethodGet, idPath("/api/v1/grammar/", grammarID), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	publicGrammarDetail := decodeBody[model.GrammarPoint](t, resp.body)
	if publicGrammarDetail.Title != "zzz测试语法" || len(publicGrammarDetail.Sections) != 1 {
		t.Fatalf("public grammar detail = %+v", publicGrammarDetail)
	}
	if strings.Contains(string(resp.body), `"source"`) {
		t.Fatalf("public grammar detail must not expose source: %s", resp.body)
	}
	grammarCount := func() int {
		manifest := decodeBody[manifestResponse](t, env.do(http.MethodGet, "/api/v1/content/manifest", alice.Token, nil).body)
		return manifest.GrammarCount
	}
	if got := grammarCount(); got != 29 {
		t.Fatalf("manifest grammarCount after create = %d, want 29", got)
	}
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/admin/grammar", admin.Token, newGrammar), http.StatusConflict, "CONFLICT")
	// grammarVersion changes so clients refresh the grammar list.
	if got := grammarVersion(); got == version {
		t.Errorf("grammarVersion = %q after an admin created a grammar point, want a change from %q", got, version)
	}

	// Create validation.
	badGrammar := []map[string]any{
		{"level": "unknown", "title": "x", "summary": "s", "sections": []any{map[string]any{"heading": "h", "body": "b"}}},
		{"level": "primary", "title": "", "summary": "s", "sections": []any{map[string]any{"heading": "h", "body": "b"}}},
		{"level": "primary", "title": "x", "summary": "", "sections": []any{map[string]any{"heading": "h", "body": "b"}}},
		{"level": "primary", "title": "x", "summary": "s", "sections": []any{}},
		{"level": "primary", "title": "x", "summary": "s", "sections": []any{map[string]any{"heading": "h", "body": ""}}},
		{"level": "primary", "title": strings.Repeat("x", 201), "summary": "s", "sections": []any{map[string]any{"heading": "h", "body": "b"}}},
	}
	for _, body := range badGrammar {
		assertErrorCode(t, env.do(http.MethodPost, "/api/v1/admin/grammar", admin.Token, body), http.StatusBadRequest, "BAD_REQUEST")
	}
	assertErrorCode(t, env.doRaw(http.MethodPost, "/api/v1/admin/grammar", admin.Token, strings.NewReader("{")), http.StatusBadRequest, "BAD_REQUEST")

	// ---- grammar: update ----
	updateGrammar := map[string]any{
		"level": "primary", "title": "zzz测试语法2", "summary": "更新摘要",
		"sections": []any{map[string]any{"heading": "新用法", "body": "新说明。"}},
		"examples": []any{},
		"tips":     []any{},
	}
	resp = env.do(http.MethodPut, idPath("/api/v1/admin/grammar/", grammarID), admin.Token, updateGrammar)
	assertStatus(t, resp, http.StatusOK)
	updatedGrammar := decodeBody[adminGrammarItem](t, resp.body)
	if updatedGrammar.ID != grammarID || updatedGrammar.Title != "zzz测试语法2" || updatedGrammar.Summary != "更新摘要" ||
		updatedGrammar.Source != model.SourceAdmin || len(updatedGrammar.Sections) != 1 || updatedGrammar.Sections[0].Heading != "新用法" {
		t.Fatalf("updated grammar = %+v", updatedGrammar)
	}
	resp = env.do(http.MethodGet, idPath("/api/v1/grammar/", grammarID), alice.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := decodeBody[model.GrammarPoint](t, resp.body); got.Title != "zzz测试语法2" || got.Summary != "更新摘要" {
		t.Fatalf("public grammar after update = %+v", got)
	}
	assertErrorCode(t, env.do(http.MethodPut, "/api/v1/admin/grammar/999999", admin.Token, updateGrammar), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodPut, "/api/v1/admin/grammar/abc", admin.Token, updateGrammar), http.StatusBadRequest, "BAD_REQUEST")
	// Renaming into an existing seed title conflicts.
	conflictGrammar := map[string]any{
		"level": "primary", "title": "一般现在时", "summary": "冲突",
		"sections": []any{map[string]any{"heading": "h", "body": "b"}},
	}
	assertErrorCode(t, env.do(http.MethodPut, idPath("/api/v1/admin/grammar/", grammarID), admin.Token, conflictGrammar), http.StatusConflict, "CONFLICT")

	// ---- grammar: soft delete, public hiding, restore ----
	resp = env.do(http.MethodDelete, idPath("/api/v1/admin/grammar/", grammarID), admin.Token, nil)
	assertStatus(t, resp, http.StatusNoContent)
	assertErrorCode(t, env.do(http.MethodGet, idPath("/api/v1/grammar/", grammarID), alice.Token, nil), http.StatusNotFound, "NOT_FOUND")
	publicGrammar = decodeBody[struct {
		Items []struct {
			ID    int64  `json:"id"`
			Level string `json:"level"`
			Title string `json:"title"`
		} `json:"items"`
	}](t, env.do(http.MethodGet, withQuery("/api/v1/grammar", map[string]string{"level": "primary", "limit": "100"}), alice.Token, nil).body)
	for _, g := range publicGrammar.Items {
		if g.ID == grammarID {
			t.Fatalf("soft-deleted grammar still in the public list")
		}
	}
	if got := grammarCount(); got != 28 {
		t.Fatalf("manifest grammarCount after delete = %d, want 28", got)
	}
	hiddenGrammar := decodeBody[adminGrammarListResp](t, env.do(http.MethodGet, withQuery("/api/v1/admin/grammar", map[string]string{"q": "zzz测试语法2"}), admin.Token, nil).body)
	if len(hiddenGrammar.Items) != 0 {
		t.Fatalf("soft-deleted grammar still in the admin list: %+v", hiddenGrammar.Items)
	}
	// Re-creating the same key restores the row (same id).
	restoreGrammar := map[string]any{
		"level": "primary", "title": "zzz测试语法2", "summary": "恢复摘要",
		"sections": []any{map[string]any{"heading": "恢复用法", "body": "恢复说明。"}},
	}
	resp = env.do(http.MethodPost, "/api/v1/admin/grammar", admin.Token, restoreGrammar)
	assertStatus(t, resp, http.StatusCreated)
	restoredGrammar := decodeBody[adminGrammarItem](t, resp.body)
	if restoredGrammar.ID != grammarID || restoredGrammar.Summary != "恢复摘要" || restoredGrammar.Source != model.SourceAdmin {
		t.Fatalf("restored grammar = %+v", restoredGrammar)
	}
	if got := grammarCount(); got != 29 {
		t.Fatalf("manifest grammarCount after restore = %d, want 29", got)
	}
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/grammar/999999", admin.Token, nil), http.StatusNotFound, "NOT_FOUND")
	assertErrorCode(t, env.do(http.MethodDelete, "/api/v1/admin/grammar/abc", admin.Token, nil), http.StatusBadRequest, "BAD_REQUEST")
}

func TestAdminSettings(t *testing.T) {
	env := newTestEnv(t, nil)
	admin := env.createAdmin("root_admin", testPassword)

	resp := env.do(http.MethodGet, "/api/v1/admin/settings", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := decodeBody[adminSettingsResp](t, resp.body); got.RegistrationMode != "open" {
		t.Fatalf("GET settings = %+v, want open", got)
	}
	resp = env.do(http.MethodPatch, "/api/v1/admin/settings", admin.Token, map[string]any{"registrationMode": "approval"})
	assertStatus(t, resp, http.StatusOK)
	if got := decodeBody[adminSettingsResp](t, resp.body); got.RegistrationMode != "approval" {
		t.Fatalf("PATCH settings = %+v, want approval", got)
	}
	resp = env.do(http.MethodGet, "/api/v1/admin/settings", admin.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := decodeBody[adminSettingsResp](t, resp.body); got.RegistrationMode != "approval" {
		t.Fatalf("GET settings after patch = %+v, want approval", got)
	}
	resp = env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{"username": "pending_user", "password": testPassword})
	assertStatus(t, resp, http.StatusCreated)
	if p := decodeBody[registerResponse](t, resp.body); !p.Pending || p.Token != "" {
		t.Fatalf("registration under approval = %+v", p)
	}
	resp = env.do(http.MethodPatch, "/api/v1/admin/settings", admin.Token, map[string]any{"registrationMode": "closed"})
	assertStatus(t, resp, http.StatusOK)
	assertErrorCode(t, env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{"username": "closed_user", "password": testPassword}), http.StatusForbidden, "REGISTRATION_CLOSED")
	resp = env.do(http.MethodPatch, "/api/v1/admin/settings", admin.Token, map[string]any{"registrationMode": "open"})
	assertStatus(t, resp, http.StatusOK)
	env.register("open_user", "Open User")

	// Validation.
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/admin/settings", admin.Token, map[string]any{"registrationMode": "bogus"}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.do(http.MethodPatch, "/api/v1/admin/settings", admin.Token, map[string]any{}), http.StatusBadRequest, "BAD_REQUEST")
	assertErrorCode(t, env.doRaw(http.MethodPatch, "/api/v1/admin/settings", admin.Token, strings.NewReader("{")), http.StatusBadRequest, "BAD_REQUEST")
	// The overview reports the current mode.
	overview := decodeBody[adminOverviewResp](t, env.do(http.MethodGet, "/api/v1/admin/overview", admin.Token, nil).body)
	if overview.RegistrationMode != "open" {
		t.Fatalf("overview registrationMode = %q, want open", overview.RegistrationMode)
	}
}

func TestAdminStaticUI(t *testing.T) {
	env := newTestEnv(t, nil)

	// GET / redirects to the admin UI.
	resp, body := env.doNoRedirect(http.MethodGet, "/")
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/admin/" {
		t.Fatalf("GET / = %d Location=%q body=%s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	// GET /admin redirects to /admin/.
	resp, body = env.doNoRedirect(http.MethodGet, "/admin")
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/admin/" {
		t.Fatalf("GET /admin = %d Location=%q body=%s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	// GET /admin/ serves the embedded index.html without authentication.
	resp, body = env.doNoRedirect(http.MethodGet, "/admin/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/ = %d body=%s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("GET /admin/ Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(strings.ToLower(body), "<html") {
		t.Fatalf("GET /admin/ body is not HTML: %s", body)
	}
	// Embedded assets are served with their content types.
	resp, body = env.doNoRedirect(http.MethodGet, "/admin/assets/admin.css")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") || strings.TrimSpace(body) == "" {
		t.Fatalf("GET /admin/assets/admin.css = %d Content-Type=%q len=%d", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
	}
	resp, body = env.doNoRedirect(http.MethodGet, "/admin/assets/admin.js")
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "javascript") || strings.TrimSpace(body) == "" {
		t.Fatalf("GET /admin/assets/admin.js = %d Content-Type=%q len=%d", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
	}
	// Unknown assets and unknown paths below /admin/ return 404.
	resp, _ = env.doNoRedirect(http.MethodGet, "/admin/assets/missing.js")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /admin/assets/missing.js = %d, want 404", resp.StatusCode)
	}
	resp, body = env.doNoRedirect(http.MethodGet, "/admin/unknown")
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(body, `"code":"NOT_FOUND"`) {
		t.Fatalf("GET /admin/unknown = %d body=%s", resp.StatusCode, body)
	}
	// The admin UI is reachable before any user exists.
	if _, err := env.store.UserCount(context.Background()); err != nil {
		t.Fatalf("UserCount: %v", err)
	}
}
