package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/config"
)

func (e *testEnv) doHeaders(method, path string, headers map[string]string, body any) apiResponse {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read body: %v", err)
	}
	return apiResponse{status: resp.StatusCode, body: raw, header: resp.Header}
}

func TestProtectedEndpointsRequireAuth(t *testing.T) {
	env := newTestEnv(t, nil)
	endpoints := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/me", nil},
		{http.MethodPatch, "/api/v1/me", map[string]any{"dailyGoal": 20}},
		{http.MethodGet, "/api/v1/content/manifest", nil},
		{http.MethodGet, "/api/v1/packs/primary/words", nil},
		{http.MethodGet, "/api/v1/words/1", nil},
		{http.MethodGet, "/api/v1/grammar", nil},
		{http.MethodGet, "/api/v1/grammar/1", nil},
		{http.MethodPost, "/api/v1/wordbook/sync", map[string]any{"items": []any{}}},
		{http.MethodGet, "/api/v1/wordbook", nil},
		{http.MethodPatch, "/api/v1/wordbook/1", map[string]any{"status": "mastered"}},
		{http.MethodPost, "/api/v1/progress/sync", map[string]any{"items": []any{}}},
		{http.MethodGet, "/api/v1/progress", nil},
		{http.MethodPost, "/api/v1/checkins", map[string]any{"date": "2026-12-22"}},
		{http.MethodGet, "/api/v1/checkins", nil},
		{http.MethodGet, "/api/v1/stats/summary", nil},
		{http.MethodPost, "/api/v1/passages/sync", map[string]any{"items": []any{}}},
		{http.MethodGet, "/api/v1/passages", nil},
		{http.MethodGet, "/api/v1/passages/1", nil},
		{http.MethodGet, "/api/v1/examples?word=abandon", nil},
		{http.MethodGet, "/api/v1/priority", nil},
		{http.MethodGet, "/api/v1/admin/overview", nil},
		{http.MethodGet, "/api/v1/admin/users", nil},
		{http.MethodPost, "/api/v1/admin/users", map[string]any{}},
		{http.MethodPatch, "/api/v1/admin/users/1", map[string]any{}},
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
		{http.MethodPatch, "/api/v1/admin/settings", map[string]any{}},
	}
	for _, ep := range endpoints {
		resp := env.do(ep.method, ep.path, "", ep.body)
		assertErrorCode(t, resp, http.StatusUnauthorized, "UNAUTHORIZED")
	}
}

func TestInvalidAuthorizationHeaders(t *testing.T) {
	env := newTestEnv(t, nil)
	auth := env.register("alice", "Alice")

	cases := map[string]string{
		"missing prefix": auth.Token,
		"wrong scheme":   "Token " + auth.Token,
		"empty bearer":   "Bearer ",
		"garbage token":  "Bearer not-a-jwt",
		"two tokens":     "Bearer " + auth.Token + " extra",
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			resp := env.doHeaders(http.MethodGet, "/api/v1/me", map[string]string{"Authorization": header}, nil)
			assertErrorCode(t, resp, http.StatusUnauthorized, "UNAUTHORIZED")
		})
	}

	// Lower-case "bearer" is accepted (scheme is case-insensitive).
	resp := env.doHeaders(http.MethodGet, "/api/v1/me", map[string]string{"Authorization": "bearer " + auth.Token}, nil)
	assertStatus(t, resp, http.StatusOK)
}

func TestCORSWildcard(t *testing.T) {
	env := newTestEnv(t, nil)

	// Preflight.
	resp := env.doHeaders(http.MethodOptions, "/api/v1/me", map[string]string{
		"Origin":                         "https://app.example",
		"Access-Control-Request-Method":  "PATCH",
		"Access-Control-Request-Headers": "authorization, content-type",
	}, nil)
	if resp.status != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204; body=%s", resp.status, resp.body)
	}
	if got := resp.header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want *", got)
	}
	if got := resp.header.Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") || !strings.Contains(got, "Content-Type") {
		t.Fatalf("Access-Control-Allow-Headers = %q", got)
	}
	if got := resp.header.Get("Access-Control-Allow-Methods"); !strings.Contains(got, "PATCH") || !strings.Contains(got, "POST") || !strings.Contains(got, "GET") {
		t.Fatalf("Access-Control-Allow-Methods = %q", got)
	}

	// Simple request with Origin also gets the header.
	resp = env.doHeaders(http.MethodGet, "/api/v1/version", map[string]string{"Origin": "https://app.example"}, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := resp.header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want *", got)
	}
}

func TestCORSConfiguredOrigins(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.Config) {
		cfg.CORSOrigins = []string{"https://app.example", "https://admin.example"}
	})

	resp := env.doHeaders(http.MethodGet, "/api/v1/version", map[string]string{"Origin": "https://app.example"}, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := resp.header.Get("Access-Control-Allow-Origin"); got != "https://app.example" {
		t.Fatalf("allowed origin echo = %q", got)
	}
	if got := resp.header.Get("Vary"); !strings.Contains(got, "Origin") {
		t.Fatalf("Vary = %q, want Origin", got)
	}

	resp = env.doHeaders(http.MethodGet, "/api/v1/version", map[string]string{"Origin": "https://evil.example"}, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := resp.header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unlisted origin received Access-Control-Allow-Origin = %q", got)
	}

	resp = env.doHeaders(http.MethodOptions, "/api/v1/me", map[string]string{"Origin": "https://evil.example"}, nil)
	if resp.status != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", resp.status)
	}
	if got := resp.header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unlisted preflight received Access-Control-Allow-Origin = %q", got)
	}

	// No Origin header -> no CORS headers.
	resp = env.doHeaders(http.MethodGet, "/api/v1/version", nil, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := resp.header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("request without Origin received Access-Control-Allow-Origin = %q", got)
	}
}

func TestLoginRateLimit(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.Config) {
		cfg.LoginRate = 2
	})
	for i, username := range []string{"user_a", "user_b"} {
		resp := env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{"username": username, "password": testPassword})
		if resp.status != http.StatusCreated {
			t.Fatalf("register %d status = %d, body=%s", i, resp.status, resp.body)
		}
	}
	resp := env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{"username": "user_c", "password": testPassword})
	assertErrorCode(t, resp, http.StatusTooManyRequests, "RATE_LIMITED")

	// The budget is shared with login for the same IP.
	resp = env.do(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "user_a", "password": testPassword})
	assertErrorCode(t, resp, http.StatusTooManyRequests, "RATE_LIMITED")

	// Unauthenticated non-auth endpoints are not rate limited.
	resp = env.do(http.MethodGet, "/healthz", "", nil)
	assertStatus(t, resp, http.StatusOK)
}

func TestLoginRateLimitDisabled(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.Config) {
		cfg.LoginRate = 0
	})
	for i := 0; i < 5; i++ {
		resp := env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{
			"username": "user_" + string(rune('a'+i)), "password": testPassword,
		})
		if resp.status != http.StatusCreated {
			t.Fatalf("register %d status = %d, want 201; body=%s", i, resp.status, resp.body)
		}
	}
}

func TestRequestBodyLimit(t *testing.T) {
	env := newTestEnv(t, nil)
	// Slightly over the 1 MiB limit.
	big := `{"username":"alice","password":"` + strings.Repeat("a", 1<<20) + `"}`
	resp := env.doRaw(http.MethodPost, "/api/v1/auth/register", "", strings.NewReader(big))
	assertErrorCode(t, resp, http.StatusBadRequest, "BAD_REQUEST")

	// A normal-sized body still works.
	resp = env.do(http.MethodPost, "/api/v1/auth/register", "", map[string]any{"username": "alice", "password": testPassword})
	assertStatus(t, resp, http.StatusCreated)
}

func TestRequestIDPropagation(t *testing.T) {
	env := newTestEnv(t, nil)

	resp := env.doHeaders(http.MethodGet, "/healthz", map[string]string{"X-Request-ID": "test-request-id-123"}, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := resp.header.Get("X-Request-ID"); got != "test-request-id-123" {
		t.Fatalf("X-Request-ID = %q, want the supplied id", got)
	}

	// Without a supplied id a new one is generated.
	resp = env.doHeaders(http.MethodGet, "/healthz", nil, nil)
	assertStatus(t, resp, http.StatusOK)
	generated := resp.header.Get("X-Request-ID")
	if generated == "" || generated == "test-request-id-123" {
		t.Fatalf("generated X-Request-ID = %q", generated)
	}

	// Invalid ids are replaced.
	resp = env.doHeaders(http.MethodGet, "/healthz", map[string]string{"X-Request-ID": "bad id with spaces"}, nil)
	assertStatus(t, resp, http.StatusOK)
	if got := resp.header.Get("X-Request-ID"); got == "bad id with spaces" || got == "" {
		t.Fatalf("invalid X-Request-ID was echoed: %q", got)
	}
}

func TestContentTypeIsJSON(t *testing.T) {
	env := newTestEnv(t, nil)
	resp := env.do(http.MethodGet, "/healthz", "", nil)
	assertStatus(t, resp, http.StatusOK)
	if ct := resp.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	// Responses must not leak the bcrypt hash.
	auth := env.register("alice", "Alice")
	resp = env.do(http.MethodGet, "/api/v1/me", auth.Token, nil)
	assertStatus(t, resp, http.StatusOK)
	if strings.Contains(string(resp.body), "passwordHash") || strings.Contains(string(resp.body), "$2a$") {
		t.Fatalf("/me leaks password data: %s", resp.body)
	}
}
