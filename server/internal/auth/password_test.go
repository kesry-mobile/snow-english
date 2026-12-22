package auth

import (
	"strings"
	"testing"
)

func TestHashAndCheckPassword(t *testing.T) {
	const pw = "snow-english-test-pw"
	hash, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == pw || strings.Contains(hash, pw) {
		t.Fatalf("hash must not contain the plaintext password")
	}
	if !strings.HasPrefix(hash, "$2a$10$") && !strings.HasPrefix(hash, "$2b$10$") {
		t.Fatalf("expected bcrypt cost 10 hash, got %q", hash)
	}
	if !CheckPassword(hash, pw) {
		t.Fatalf("CheckPassword rejected the correct password")
	}
	if CheckPassword(hash, "wrong-password") {
		t.Fatalf("CheckPassword accepted a wrong password")
	}
	if CheckPassword(hash, "") {
		t.Fatalf("CheckPassword accepted an empty password")
	}
	if CheckPassword("not-a-bcrypt-hash", pw) {
		t.Fatalf("CheckPassword accepted an invalid hash")
	}
	if CheckPassword("", pw) {
		t.Fatalf("CheckPassword accepted an empty hash")
	}
}

func TestHashPasswordUsesFreshSalt(t *testing.T) {
	a, err := HashPassword("same-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	b, err := HashPassword("same-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if a == b {
		t.Fatalf("two hashes of the same password must differ (random salt)")
	}
	if !CheckPassword(a, "same-password") || !CheckPassword(b, "same-password") {
		t.Fatalf("both hashes must verify")
	}
}

func TestHashPasswordEmpty(t *testing.T) {
	if _, err := HashPassword(""); err == nil {
		t.Fatalf("HashPassword(\"\") must fail")
	}
}

func TestLongPasswordBeyondBcryptLimit(t *testing.T) {
	// bcrypt only handles 72 bytes; longer (but policy-valid) passwords must
	// still hash and verify deterministically without silent truncation.
	long := strings.Repeat("a", 100)
	if err := ValidatePassword(long); err != nil {
		t.Fatalf("ValidatePassword rejected a 100-character password: %v", err)
	}
	hash, err := HashPassword(long)
	if err != nil {
		t.Fatalf("HashPassword(long): %v", err)
	}
	if !CheckPassword(hash, long) {
		t.Fatalf("long password failed verification")
	}
	// Passwords differing only after the 72nd byte must not collide.
	other := strings.Repeat("a", 99) + "b"
	if CheckPassword(hash, other) {
		t.Fatalf("long passwords that differ only in the tail must not verify")
	}
}

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{"empty", "", true},
		{"7 ascii", "1234567", true},
		{"8 ascii", "12345678", false},
		{"72 ascii", strings.Repeat("x", 72), false},
		{"100 ascii", strings.Repeat("x", 100), false},
		{"128 ascii", strings.Repeat("x", 128), false},
		{"129 ascii", strings.Repeat("x", 129), true},
		{"8 chinese runes", "密码密码密码密码", false},
		{"7 chinese runes", "密码密码密码密", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePassword(tc.password)
			if tc.wantErr && err == nil {
				t.Fatalf("ValidatePassword(%q) = nil, want error", tc.password)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("ValidatePassword(%q) = %v, want nil", tc.password, err)
			}
		})
	}
}

func TestValidUsername(t *testing.T) {
	valid := []string{"abc", "alice_01", "A_1", strings.Repeat("a", 32)}
	for _, u := range valid {
		if !ValidUsername(u) {
			t.Errorf("ValidUsername(%q) = false, want true", u)
		}
	}
	invalid := []string{"", "ab", "a b", "alice!", "用户名", "alice-1", "alice.1", strings.Repeat("a", 33), " alice"}
	for _, u := range invalid {
		if ValidUsername(u) {
			t.Errorf("ValidUsername(%q) = true, want false", u)
		}
	}
}
