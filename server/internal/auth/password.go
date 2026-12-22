// Package auth provides password hashing and JWT helpers.
package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	// MinPasswordLength and MaxPasswordLength bound passwords (in runes).
	MinPasswordLength = 8
	MaxPasswordLength = 128
	// bcryptMaxBytes is the maximum input length bcrypt handles directly.
	bcryptMaxBytes = 72
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

// ValidUsername reports whether s matches ^[A-Za-z0-9_]{3,32}$.
func ValidUsername(s string) bool {
	return usernamePattern.MatchString(s)
}

// ValidatePassword checks the password length policy (8-128 characters).
func ValidatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLength {
		return fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	}
	if n > MaxPasswordLength {
		return fmt.Errorf("password must be at most %d characters", MaxPasswordLength)
	}
	return nil
}

// preparePassword keeps the bcrypt input within its 72-byte limit without
// silently truncating long passwords: inputs longer than 72 bytes are replaced
// by their base64-encoded SHA-256 digest (43 bytes). The transformation is
// deterministic and length-based, so hashing and verification agree.
func preparePassword(password string) []byte {
	if len(password) <= bcryptMaxBytes {
		return []byte(password)
	}
	sum := sha256.Sum256([]byte(password))
	out := make([]byte, base64.RawStdEncoding.EncodedLen(len(sum)))
	base64.RawStdEncoding.Encode(out, sum[:])
	return out
}

// HashPassword hashes password with bcrypt at the default cost (10).
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("password is empty")
	}
	hash, err := bcrypt.GenerateFromPassword(preparePassword(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword reports whether password matches the bcrypt hash.
func CheckPassword(hash, password string) bool {
	if hash == "" || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), preparePassword(password)) == nil
}
