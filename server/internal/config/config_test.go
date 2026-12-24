package config

import (
	"strings"
	"testing"
	"time"
)

func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

func TestDefaults(t *testing.T) {
	cfg, err := FromEnv(envFrom(nil))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", cfg.Addr)
	}
	if cfg.DBPath != "/data/snow.db" {
		t.Errorf("DBPath = %q, want /data/snow.db", cfg.DBPath)
	}
	if cfg.JWTTTL != 720*time.Hour {
		t.Errorf("JWTTTL = %v, want 720h", cfg.JWTTTL)
	}
	if len(cfg.CORSOrigins) != 1 || cfg.CORSOrigins[0] != "*" {
		t.Errorf("CORSOrigins = %v, want [*]", cfg.CORSOrigins)
	}
	if !cfg.Seed {
		t.Errorf("Seed = false, want true")
	}
	if cfg.LoginRate != 20 {
		t.Errorf("LoginRate = %d, want 20", cfg.LoginRate)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.RegistrationMode != "open" {
		t.Errorf("RegistrationMode = %q, want open", cfg.RegistrationMode)
	}
	if cfg.AdminUsername != "" || cfg.AdminPassword != "" {
		t.Errorf("admin bootstrap credentials should be empty by default: %q/%q", cfg.AdminUsername, cfg.AdminPassword)
	}
	if !cfg.Enrich {
		t.Errorf("Enrich = false, want true by default")
	}
	if cfg.EnrichRate != 600 {
		t.Errorf("EnrichRate = %d, want 600", cfg.EnrichRate)
	}
	if !cfg.GeneratedSecret {
		t.Errorf("GeneratedSecret = false, want true when SNOW_JWT_SECRET is unset")
	}
	if len(cfg.JWTSecret) < 32 {
		t.Errorf("generated JWT secret is too short: %d chars", len(cfg.JWTSecret))
	}
}

func TestGeneratedSecretsDiffer(t *testing.T) {
	a, err := FromEnv(envFrom(nil))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	b, err := FromEnv(envFrom(nil))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if a.JWTSecret == b.JWTSecret {
		t.Fatalf("two generated secrets must differ")
	}
}

func TestOverrides(t *testing.T) {
	cfg, err := FromEnv(envFrom(map[string]string{
		"SNOW_ADDR":         "127.0.0.1:9090",
		"SNOW_DB_PATH":      "/tmp/snow.db",
		"SNOW_JWT_SECRET":   "explicit-secret",
		"SNOW_JWT_TTL":      "1h30m",
		"SNOW_CORS_ORIGINS": "https://app.example, https://admin.example ,",
		"SNOW_SEED":         "false",
		"SNOW_LOGIN_RATE":   "5",
		"SNOW_LOG_LEVEL":    "debug",
		"SNOW_ADMIN_USERNAME":   "root_admin",
		"SNOW_ADMIN_PASSWORD":   "{{SECRET_srr2x3ab}}",
		"SNOW_REGISTRATION_MODE": "approval",
		"SNOW_ENRICH":            "false",
		"SNOW_ENRICH_RATE":       "0",
	}))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if cfg.Addr != "127.0.0.1:9090" {
		t.Errorf("Addr = %q", cfg.Addr)
	}
	if cfg.DBPath != "/tmp/snow.db" {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
	if cfg.JWTSecret != "explicit-secret" || cfg.GeneratedSecret {
		t.Errorf("JWTSecret = %q, GeneratedSecret = %v", cfg.JWTSecret, cfg.GeneratedSecret)
	}
	if cfg.JWTTTL != 90*time.Minute {
		t.Errorf("JWTTTL = %v, want 1h30m", cfg.JWTTTL)
	}
	if len(cfg.CORSOrigins) != 2 || cfg.CORSOrigins[0] != "https://app.example" || cfg.CORSOrigins[1] != "https://admin.example" {
		t.Errorf("CORSOrigins = %v", cfg.CORSOrigins)
	}
	if cfg.Seed {
		t.Errorf("Seed = true, want false")
	}
	if cfg.LoginRate != 5 {
		t.Errorf("LoginRate = %d, want 5", cfg.LoginRate)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	if cfg.AdminUsername != "root_admin" || cfg.AdminPassword != "{{SECRET_srr2x3ab}}" {
		t.Errorf("admin bootstrap credentials = %q/%q", cfg.AdminUsername, cfg.AdminPassword)
	}
	if cfg.RegistrationMode != "approval" {
		t.Errorf("RegistrationMode = %q, want approval", cfg.RegistrationMode)
	}
	if cfg.Enrich {
		t.Errorf("Enrich = true, want false")
	}
	if cfg.EnrichRate != 0 {
		t.Errorf("EnrichRate = %d, want 0 (unlimited)", cfg.EnrichRate)
	}
}

func TestInvalidValues(t *testing.T) {
	cases := map[string]map[string]string{
		"bad ttl":        {"SNOW_JWT_TTL": "not-a-duration"},
		"zero ttl":       {"SNOW_JWT_TTL": "0s"},
		"negative ttl":   {"SNOW_JWT_TTL": "-1h"},
		"bad seed":       {"SNOW_SEED": "maybe"},
		"bad login rate": {"SNOW_LOGIN_RATE": "many"},
		"negative rate":  {"SNOW_LOGIN_RATE": "-1"},
		"bad log level":  {"SNOW_LOG_LEVEL": "trace"},
		"bad registration mode": {"SNOW_REGISTRATION_MODE": "invite"},
		"bad enrich":            {"SNOW_ENRICH": "maybe"},
		"bad enrich rate":       {"SNOW_ENRICH_RATE": "many"},
		"negative enrich rate": {"SNOW_ENRICH_RATE": "-1"},
		"admin username without password": {"SNOW_ADMIN_USERNAME": "root_admin"},
		"admin password without username": {"SNOW_ADMIN_PASSWORD": "{{SECRET_srr2x3ab}}"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := FromEnv(envFrom(env)); err == nil {
				t.Fatalf("FromEnv(%v) = nil error, want error", env)
			}
		})
	}
}

func TestZeroLoginRateAllowed(t *testing.T) {
	cfg, err := FromEnv(envFrom(map[string]string{"SNOW_LOGIN_RATE": "0"}))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if cfg.LoginRate != 0 {
		t.Fatalf("LoginRate = %d, want 0", cfg.LoginRate)
	}
}

func TestEnrichRateOverride(t *testing.T) {
	cfg, err := FromEnv(envFrom(map[string]string{"SNOW_ENRICH_RATE": "150"}))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if cfg.EnrichRate != 150 {
		t.Fatalf("EnrichRate = %d, want 150", cfg.EnrichRate)
	}
}

func TestWeakJWTSecret(t *testing.T) {
	cases := map[string]bool{
		"":                         true,
		"short":                    true,
		strings.Repeat("a", 31):    true,
		strings.Repeat("a", 32):    false,
		PlaceholderJWTSecret:       true,
		PlaceholderJWTSecret + "x": false,
	}
	for secret, want := range cases {
		if got := WeakJWTSecret(secret); got != want {
			t.Errorf("WeakJWTSecret(%q) = %v, want %v", secret, got, want)
		}
	}

	// A weak configured secret does not fail configuration loading; the
	// placeholder is recognised even though it is longer than 32 bytes.
	cfg, err := FromEnv(envFrom(map[string]string{"SNOW_JWT_SECRET": PlaceholderJWTSecret}))
	if err != nil {
		t.Fatalf("FromEnv(placeholder secret): %v", err)
	}
	if cfg.GeneratedSecret || cfg.JWTSecret != PlaceholderJWTSecret {
		t.Fatalf("placeholder secret was not kept as configured: %+v", cfg.JWTSecret)
	}
	if !WeakJWTSecret(cfg.JWTSecret) {
		t.Fatalf("placeholder secret must be reported as weak")
	}
	// A generated secret is never weak.
	generated, err := FromEnv(envFrom(nil))
	if err != nil {
		t.Fatalf("FromEnv(): %v", err)
	}
	if WeakJWTSecret(generated.JWTSecret) {
		t.Fatalf("generated secret reported as weak: %d bytes", len(generated.JWTSecret))
	}
}

func TestOriginAllowed(t *testing.T) {
	wildcard, err := FromEnv(envFrom(nil))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if !wildcard.AllowsAnyOrigin() {
		t.Fatalf("default config should allow any origin")
	}
	if !wildcard.OriginAllowed("https://anything.example") {
		t.Fatalf("wildcard should allow any non-empty origin")
	}
	if wildcard.OriginAllowed("") {
		t.Fatalf("empty origin must never be allowed")
	}

	restricted, err := FromEnv(envFrom(map[string]string{"SNOW_CORS_ORIGINS": "https://app.example,https://b.example"}))
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if restricted.AllowsAnyOrigin() {
		t.Fatalf("restricted config must not allow any origin")
	}
	if !restricted.OriginAllowed("https://app.example") {
		t.Fatalf("listed origin should be allowed")
	}
	if !restricted.OriginAllowed("https://b.example") {
		t.Fatalf("second listed origin should be allowed")
	}
	if restricted.OriginAllowed("https://evil.example") {
		t.Fatalf("unlisted origin must be rejected")
	}
	if strings.Contains(strings.Join(restricted.CORSOrigins, ","), " ") {
		t.Fatalf("origins should be trimmed: %v", restricted.CORSOrigins)
	}
}
