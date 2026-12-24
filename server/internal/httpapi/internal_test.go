package httpapi

import (
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/config"
)

func TestRecovererReturnsJSON500(t *testing.T) {
	s := &Server{
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		cfg: &config.Config{CORSOrigins: []string{"*"}},
	}
	h := s.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":"INTERNAL"`) {
		t.Fatalf("panic response is not the INTERNAL envelope: %s", rec.Body.String())
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("panic response is missing X-Request-ID")
	}
}

func TestRateLimiterTokensAndRefill(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	l := newRateLimiter(2)
	l.now = func() time.Time { return now }

	if !l.allow("ip1") || !l.allow("ip1") {
		t.Fatalf("first two requests should be allowed")
	}
	if l.allow("ip1") {
		t.Fatalf("third request in the same minute should be limited")
	}
	if !l.allow("ip2") {
		t.Fatalf("a different key has its own bucket")
	}

	// After 30 seconds one token has been refilled.
	now = now.Add(30 * time.Second)
	if !l.allow("ip1") {
		t.Fatalf("refilled token should be allowed")
	}
	if l.allow("ip1") {
		t.Fatalf("bucket should be empty again")
	}

	// Tokens are capped at the configured limit.
	now = now.Add(10 * time.Minute)
	if !l.allow("ip1") || !l.allow("ip1") {
		t.Fatalf("bucket should be full after a long idle period")
	}
	if l.allow("ip1") {
		t.Fatalf("bucket must not exceed the limit")
	}
}

func TestRateLimiterDisabled(t *testing.T) {
	l := newRateLimiter(0)
	for i := 0; i < 100; i++ {
		if !l.allow("ip") {
			t.Fatalf("disabled limiter rejected request %d", i)
		}
	}
	var nilLimiter *rateLimiter
	if !nilLimiter.allow("ip") {
		t.Fatalf("nil limiter must allow requests")
	}
}

func TestIDCursorRoundTrip(t *testing.T) {
	encoded := encodeIDCursor(101)
	if encoded != "eyJpZCI6MTAxfQ==" {
		t.Fatalf("encodeIDCursor(101) = %q, want eyJpZCI6MTAxfQ==", encoded)
	}
	id, err := decodeIDCursor(encoded)
	if err != nil || id != 101 {
		t.Fatalf("decodeIDCursor = %d, %v", id, err)
	}
	// Unpadded base64url is accepted too.
	unpadded := strings.TrimRight(encoded, "=")
	if id, err := decodeIDCursor(unpadded); err != nil || id != 101 {
		t.Fatalf("decodeIDCursor(unpadded) = %d, %v", id, err)
	}
	for _, bad := range []string{"!!!", base64.URLEncoding.EncodeToString([]byte("not-json")), base64.URLEncoding.EncodeToString([]byte(`{"id":-1}`))} {
		if _, err := decodeIDCursor(bad); err == nil {
			t.Errorf("decodeIDCursor(%q) = nil error, want error", bad)
		}
	}
}

func TestSyncCursorRoundTrip(t *testing.T) {
	encoded := encodeSyncCursor("2026-12-22T08:00:00Z", 55)
	cursor, err := decodeSyncCursor(encoded)
	if err != nil {
		t.Fatalf("decodeSyncCursor: %v", err)
	}
	if cursor.UpdatedAt != "2026-12-22T08:00:00Z" || cursor.ID != 55 {
		t.Fatalf("cursor = %+v", cursor)
	}
	// Unpadded base64url is accepted.
	if _, err := decodeSyncCursor(strings.TrimRight(encoded, "=")); err != nil {
		t.Fatalf("decodeSyncCursor(unpadded): %v", err)
	}
	bad := []string{
		"!!!",
		base64.URLEncoding.EncodeToString([]byte("not-json")),
		base64.URLEncoding.EncodeToString([]byte(`{"updatedAt":"","id":1}`)),
		base64.URLEncoding.EncodeToString([]byte(`{"updatedAt":"not-a-time","id":1}`)),
		base64.URLEncoding.EncodeToString([]byte(`{"updatedAt":"2026-12-22T08:00:00Z","id":-1}`)),
	}
	for _, raw := range bad {
		if _, err := decodeSyncCursor(raw); err == nil {
			t.Errorf("decodeSyncCursor(%q) = nil error, want error", raw)
		}
	}
}

func TestParseLimit(t *testing.T) {
	cases := []struct {
		raw     string
		def     int
		max     int
		want    int
		wantErr bool
	}{
		{"", 200, 500, 200, false},
		{"1", 200, 500, 1, false},
		{"500", 200, 500, 500, false},
		{"9999", 200, 500, 500, false},
		{"0", 200, 500, 0, true},
		{"-1", 200, 500, 0, true},
		{"abc", 200, 500, 0, true},
	}
	for _, tc := range cases {
		got, err := parseLimit(tc.raw, tc.def, tc.max)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseLimit(%q) = %d, want error", tc.raw, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("parseLimit(%q) = %d, %v, want %d", tc.raw, got, err, tc.want)
		}
	}
}

func TestParseSinceNormalizesToUTC(t *testing.T) {
	since, err := parseSince("2026-12-22T16:00:00+08:00")
	if err != nil {
		t.Fatalf("parseSince: %v", err)
	}
	if since == nil || *since != "2026-12-22T08:00:00Z" {
		t.Fatalf("parseSince = %v, want 2026-12-22T08:00:00Z", since)
	}
	if since, err := parseSince(""); err != nil || since != nil {
		t.Fatalf("parseSince(\"\") = %v, %v", since, err)
	}
	for _, bad := range []string{"2026-12-22", "yesterday", "2026-12-22 08:00:00"} {
		if _, err := parseSince(bad); err == nil {
			t.Errorf("parseSince(%q) = nil error, want error", bad)
		}
	}
}

func TestParseDateAndID(t *testing.T) {
	if _, err := parseDate("2026-12-22"); err != nil {
		t.Fatalf("parseDate valid: %v", err)
	}
	for _, bad := range []string{"", "2026-2-2", "2026/12/22", "2026-13-01", "2026-12-32", "2026-12-22T00:00:00Z"} {
		if _, err := parseDate(bad); err == nil {
			t.Errorf("parseDate(%q) = nil error, want error", bad)
		}
	}
	if id, err := parseID("42"); err != nil || id != 42 {
		t.Fatalf("parseID(42) = %d, %v", id, err)
	}
	for _, bad := range []string{"0", "-1", "abc", "", "1.5"} {
		if _, err := parseID(bad); err == nil {
			t.Errorf("parseID(%q) = nil error, want error", bad)
		}
	}
}

func TestValidRequestID(t *testing.T) {
	for _, ok := range []string{"abc", "req-123", "A_b.c", strings.Repeat("a", 64)} {
		if !validRequestID(ok) {
			t.Errorf("validRequestID(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", "has space", "line\nbreak", "semi;colon", strings.Repeat("a", 65)} {
		if validRequestID(bad) {
			t.Errorf("validRequestID(%q) = true, want false", bad)
		}
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.5:12345"
	if got := clientIP(req); got != "203.0.113.5" {
		t.Fatalf("clientIP = %q, want 203.0.113.5", got)
	}
	// Forwarded headers must not influence the rate-limit key.
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	if got := clientIP(req); got != "203.0.113.5" {
		t.Fatalf("clientIP used a spoofable header: %q", got)
	}
}

func TestRateLimitKeyIPv6UsesPrefix(t *testing.T) {
	cases := []struct {
		remote string
		want   string
	}{
		// Interface identifiers inside one /64 share a single key.
		{"[2001:db8:1:2:3:4:5:6]:443", "2001:db8:1:2::/64"},
		{"[2001:db8:1:2:ffff:ffff:ffff:ffff]:443", "2001:db8:1:2::/64"},
		{"[2001:db8:1:3::1]:443", "2001:db8:1:3::/64"},
		// Link-local addresses are keyed individually (a zone suffix is not an
		// IP and is returned verbatim).
		{"[fe80::1%eth0]:443", "fe80::1%eth0"},
		{"[FE80::1234:5678]:443", "FE80::1234:5678"},
		// IPv4 stays as-is, including the IPv4-mapped IPv6 form.
		{"198.51.100.7:9", "198.51.100.7"},
		{"[::ffff:198.51.100.7]:9", "198.51.100.7"},
		// Unparseable peers keep the raw RemoteAddr.
		{"not-an-address", "not-an-address"},
		{"[2001:db8::1]", "[2001:db8::1]"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = tc.remote
		if got := rateLimitKey(req); got != tc.want {
			t.Errorf("rateLimitKey(%q) = %q, want %q", tc.remote, got, tc.want)
		}
	}
}

func TestTimezoneOffset(t *testing.T) {
	cases := []struct {
		header string
		want   int
	}{
		{"", 0},
		{"480", 480},
		{" 480 ", 480},
		{"+480", 480},
		{"0", 0},
		{"-480", -480},
		{"-720", -720},
		{"840", 840},
		// Out of range or malformed values fall back to UTC.
		{"-721", 0},
		{"841", 0},
		{"abc", 0},
		{"12.5", 0},
		{"UTC+8", 0},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.header != "" {
			req.Header.Set(timezoneHeader, tc.header)
		}
		if got := timezoneOffset(req); got != tc.want {
			t.Errorf("timezoneOffset(%q) = %d, want %d", tc.header, got, tc.want)
		}
	}
}

func TestClientNowUsesTimezone(t *testing.T) {
	// The offset decides the calendar date of "today": it is the zone of the
	// returned time, while the instant itself stays the current one.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(timezoneHeader, "480")
	now := clientNow(req)
	if _, offset := now.Zone(); offset != 8*60*60 {
		t.Fatalf("clientNow zone offset = %d seconds, want %d", offset, 8*60*60)
	}
	if d := time.Since(now); d < -time.Minute || d > time.Minute {
		t.Fatalf("clientNow is not the current time (delta %v)", d)
	}

	// Without the header, and with an invalid one, the time is in UTC.
	for _, header := range []string{"", "abc", "900"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			req.Header.Set(timezoneHeader, header)
		}
		if _, offset := clientNow(req).Zone(); offset != 0 {
			t.Fatalf("clientNow with header %q has a non-UTC offset, want 0", header)
		}
	}
}
