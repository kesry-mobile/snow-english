// Package config parses server configuration from environment variables.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Defaults for every supported environment variable.
const (
	DefaultAddr      = ":8080"
	DefaultDBPath    = "/data/snow.db"
	DefaultJWTTTL    = 720 * time.Hour
	DefaultCORS      = "*"
	DefaultSeed      = true
	DefaultLoginRate = 20
	DefaultLogLevel  = "info"
	// DefaultRegistrationMode keeps the historical open-registration behavior.
	DefaultRegistrationMode = "open"
	// DefaultEnrich enables the background word-translation enrichment.
	DefaultEnrich = true
	// DefaultEnrichRate is the default number of dictionary lookups the
	// enrichment worker may perform per hour.
	DefaultEnrichRate = 600
	// MinJWTSecretBytes is the minimum length of an acceptable SNOW_JWT_SECRET.
	MinJWTSecretBytes = 32
	// PlaceholderJWTSecret is the example value shown in the README and the
	// deployment template. It must never be used as a real secret.
	PlaceholderJWTSecret = "change-me-to-a-long-random-string"
)

// Config is the fully resolved server configuration.
type Config struct {
	// Addr is the TCP listen address (SNOW_ADDR).
	Addr string
	// DBPath is the SQLite database file path (SNOW_DB_PATH).
	DBPath string
	// JWTSecret is the HS256 signing key (SNOW_JWT_SECRET).
	JWTSecret string
	// JWTTTL is the token lifetime (SNOW_JWT_TTL).
	JWTTTL time.Duration
	// CORSOrigins lists allowed origins; "*" allows any origin (SNOW_CORS_ORIGINS).
	CORSOrigins []string
	// Seed enables the idempotent content import at startup (SNOW_SEED).
	Seed bool
	// LoginRate is the per-IP per-minute budget for register/login; 0 disables
	// rate limiting (SNOW_LOGIN_RATE).
	LoginRate int
	// LogLevel is one of debug/info/warn/error (SNOW_LOG_LEVEL).
	LogLevel string
	// GeneratedSecret is true when JWTSecret was generated because the
	// environment variable was unset.
	GeneratedSecret bool
	// AdminUsername and AdminPassword bootstrap an admin account at startup
	// (SNOW_ADMIN_USERNAME / SNOW_ADMIN_PASSWORD). Both empty disables it.
	AdminUsername string
	AdminPassword string
	// RegistrationMode is the initial value written to
	// app_settings.registration_mode when it does not exist yet
	// (SNOW_REGISTRATION_MODE: open/approval/closed).
	RegistrationMode string
	// Enrich enables the background wordbook translation enrichment worker
	// (SNOW_ENRICH, default true).
	Enrich bool
	// EnrichRate is the maximum number of dictionary lookups the enrichment
	// worker performs per hour; 0 means unlimited (SNOW_ENRICH_RATE, default
	// 600). It bounds how many third-party requests registered users can
	// trigger through word collection.
	EnrichRate int
}

// Load reads configuration from the process environment.
func Load() (*Config, error) {
	return FromEnv(os.Getenv)
}

// FromEnv builds a Config using getenv. It is exported so tests can supply a
// fake environment.
func FromEnv(getenv func(string) string) (*Config, error) {
	cfg := &Config{
		Addr:             DefaultAddr,
		DBPath:           DefaultDBPath,
		JWTTTL:           DefaultJWTTTL,
		CORSOrigins:      []string{DefaultCORS},
		Seed:             DefaultSeed,
		LoginRate:        DefaultLoginRate,
		LogLevel:         DefaultLogLevel,
		RegistrationMode: DefaultRegistrationMode,
		Enrich:           DefaultEnrich,
		EnrichRate:       DefaultEnrichRate,
	}

	if v := strings.TrimSpace(getenv("SNOW_ADDR")); v != "" {
		cfg.Addr = v
	}
	if v := strings.TrimSpace(getenv("SNOW_DB_PATH")); v != "" {
		cfg.DBPath = v
	}
	if v := strings.TrimSpace(getenv("SNOW_JWT_SECRET")); v != "" {
		cfg.JWTSecret = v
	} else {
		secret, err := generateSecret()
		if err != nil {
			return nil, fmt.Errorf("generate jwt secret: %w", err)
		}
		cfg.JWTSecret = secret
		cfg.GeneratedSecret = true
	}
	if v := strings.TrimSpace(getenv("SNOW_JWT_TTL")); v != "" {
		ttl, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SNOW_JWT_TTL %q: %w", v, err)
		}
		if ttl <= 0 {
			return nil, fmt.Errorf("invalid SNOW_JWT_TTL %q: must be positive", v)
		}
		cfg.JWTTTL = ttl
	}
	if v := strings.TrimSpace(getenv("SNOW_CORS_ORIGINS")); v != "" {
		cfg.CORSOrigins = splitOrigins(v)
	}
	if v := strings.TrimSpace(getenv("SNOW_SEED")); v != "" {
		seed, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SNOW_SEED %q: %w", v, err)
		}
		cfg.Seed = seed
	}
	if v := strings.TrimSpace(getenv("SNOW_LOGIN_RATE")); v != "" {
		rate, err := strconv.Atoi(v)
		if err != nil || rate < 0 {
			return nil, fmt.Errorf("invalid SNOW_LOGIN_RATE %q: must be a non-negative integer", v)
		}
		cfg.LoginRate = rate
	}
	if v := strings.TrimSpace(getenv("SNOW_LOG_LEVEL")); v != "" {
		switch strings.ToLower(v) {
		case "debug", "info", "warn", "error":
			cfg.LogLevel = strings.ToLower(v)
		default:
			return nil, fmt.Errorf("invalid SNOW_LOG_LEVEL %q: must be debug, info, warn or error", v)
		}
	}
	cfg.AdminUsername = strings.TrimSpace(getenv("SNOW_ADMIN_USERNAME"))
	cfg.AdminPassword = getenv("SNOW_ADMIN_PASSWORD")
	if (cfg.AdminUsername == "") != (cfg.AdminPassword == "") {
		return nil, fmt.Errorf("SNOW_ADMIN_USERNAME and SNOW_ADMIN_PASSWORD must be set together")
	}
	if v := strings.TrimSpace(getenv("SNOW_REGISTRATION_MODE")); v != "" {
		switch strings.ToLower(v) {
		case "open", "approval", "closed":
			cfg.RegistrationMode = strings.ToLower(v)
		default:
			return nil, fmt.Errorf("invalid SNOW_REGISTRATION_MODE %q: must be open, approval or closed", v)
		}
	}
	if v := strings.TrimSpace(getenv("SNOW_ENRICH")); v != "" {
		enrich, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SNOW_ENRICH %q: %w", v, err)
		}
		cfg.Enrich = enrich
	}
	if v := strings.TrimSpace(getenv("SNOW_ENRICH_RATE")); v != "" {
		rate, err := strconv.Atoi(v)
		if err != nil || rate < 0 {
			return nil, fmt.Errorf("invalid SNOW_ENRICH_RATE %q: must be a non-negative integer", v)
		}
		cfg.EnrichRate = rate
	}
	return cfg, nil
}

// WeakJWTSecret reports whether a configured SNOW_JWT_SECRET must not be used
// in production: it is shorter than MinJWTSecretBytes or equals the
// documented placeholder. Startup is not aborted; the caller should warn.
func WeakJWTSecret(secret string) bool {
	return len(secret) < MinJWTSecretBytes || secret == PlaceholderJWTSecret
}

// AllowsAnyOrigin reports whether the CORS configuration is a wildcard.
func (c *Config) AllowsAnyOrigin() bool {
	for _, o := range c.CORSOrigins {
		if o == "*" {
			return true
		}
	}
	return false
}

// OriginAllowed reports whether origin may receive CORS headers.
func (c *Config) OriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	if c.AllowsAnyOrigin() {
		return true
	}
	for _, o := range c.CORSOrigins {
		if strings.EqualFold(o, origin) {
			return true
		}
	}
	return false
}

func splitOrigins(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{DefaultCORS}
	}
	return out
}

func generateSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
