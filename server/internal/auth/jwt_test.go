package auth

import (
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var testSecret = []byte("test-secret-0123456789abcdef0123456789abcdef")

func TestIssueAndParseToken(t *testing.T) {
	token, err := IssueToken(testSecret, time.Hour, 42, 0)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if strings.Count(token, ".") != 2 {
		t.Fatalf("token is not a compact JWT: %q", token)
	}
	uid, ver, err := ParseToken(testSecret, token)
	if err != nil {
		t.Fatalf("ParseToken: %v", err)
	}
	if uid != 42 {
		t.Fatalf("ParseToken returned user id %d, want 42", uid)
	}
	if ver != 0 {
		t.Fatalf("ParseToken returned token version %d, want 0", ver)
	}
}

func TestTokenVersionRoundTrip(t *testing.T) {
	for _, version := range []int{0, 1, 7, 123456} {
		token, err := IssueToken(testSecret, time.Hour, 42, version)
		if err != nil {
			t.Fatalf("IssueToken(version %d): %v", version, err)
		}
		uid, ver, err := ParseToken(testSecret, token)
		if err != nil {
			t.Fatalf("ParseToken(version %d): %v", version, err)
		}
		if uid != 42 || ver != version {
			t.Fatalf("ParseToken = (%d, %d), want (42, %d)", uid, ver, version)
		}
	}

	// The claim is carried as "ver" in the payload.
	token, err := IssueToken(testSecret, time.Hour, 42, 3)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected token shape")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if !strings.Contains(string(payload), `"ver":3`) {
		t.Fatalf("payload %s does not carry ver=3", payload)
	}
}

// signClaims signs arbitrary claims with the test secret, producing tokens
// that IssueToken would never create.
func signClaims(t *testing.T, claims jwt.Claims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testSecret)
	if err != nil {
		t.Fatalf("sign claims: %v", err)
	}
	return signed
}

func TestParseTokenWithoutVersionIsZero(t *testing.T) {
	// Tokens issued before the "ver" claim existed must keep working as
	// version 0 until the user's password changes.
	legacy := signClaims(t, jwt.RegisteredClaims{
		Subject:   "5",
		Issuer:    tokenIssuer,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	uid, ver, err := ParseToken(testSecret, legacy)
	if err != nil {
		t.Fatalf("ParseToken(legacy token): %v", err)
	}
	if uid != 5 || ver != 0 {
		t.Fatalf("ParseToken(legacy token) = (%d, %d), want (5, 0)", uid, ver)
	}
}

func TestParseTokenRejectsNonIntegerVersion(t *testing.T) {
	claims := jwt.MapClaims{
		"iss": tokenIssuer,
		"sub": "5",
		"exp": time.Now().Add(time.Hour).Unix(),
		"ver": "abc",
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testSecret)
	if err != nil {
		t.Fatalf("sign claims: %v", err)
	}
	if _, _, err := ParseToken(testSecret, signed); err == nil {
		t.Fatalf("ParseToken accepted a token whose ver claim is not an integer")
	}
}

func TestValidTokenVersion(t *testing.T) {
	cases := []struct {
		token, user int
		want        bool
	}{
		{0, 0, true},
		{3, 3, true},
		{0, 1, false}, // issued before the password changed
		{2, 1, false}, // issued for a version the user never had (or left behind)
		{4, 3, false},
	}
	for _, tc := range cases {
		if got := ValidTokenVersion(tc.token, tc.user); got != tc.want {
			t.Errorf("ValidTokenVersion(%d, %d) = %v, want %v", tc.token, tc.user, got, tc.want)
		}
	}
}

func TestParseTokenExpired(t *testing.T) {
	token, err := IssueToken(testSecret, -time.Minute, 7, 0)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if _, _, err := ParseToken(testSecret, token); err == nil {
		t.Fatalf("ParseToken accepted an expired token")
	}
}

func TestParseTokenTampered(t *testing.T) {
	token, err := IssueToken(testSecret, time.Hour, 7, 0)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected token shape")
	}
	payload := []byte(parts[1])
	if payload[0] == 'e' {
		payload[0] = 'f'
	} else {
		payload[0] = 'e'
	}
	tampered := parts[0] + "." + string(payload) + "." + parts[2]
	if tampered == token {
		t.Fatalf("test failed to modify the token")
	}
	if _, _, err := ParseToken(testSecret, tampered); err == nil {
		t.Fatalf("ParseToken accepted a tampered payload")
	}

	// A modified signature must also be rejected.
	// Flip a decoded signature byte rather than a base64 character: changing
	// only the trailing unused padding bits of the last character would decode
	// to the same signature bytes and not actually tamper with it.
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	sig[0] ^= 0xff
	badSig := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(sig)
	if _, _, err := ParseToken(testSecret, badSig); err == nil {
		t.Fatalf("ParseToken accepted a tampered signature")
	}
}

func TestParseTokenWrongSecret(t *testing.T) {
	token, err := IssueToken(testSecret, time.Hour, 7, 0)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if _, _, err := ParseToken([]byte("another-secret"), token); err == nil {
		t.Fatalf("ParseToken accepted a token signed with a different secret")
	}
}

func TestParseTokenRejectsOtherAlgorithms(t *testing.T) {
	claims := jwt.RegisteredClaims{
		Subject:   "1",
		Issuer:    tokenIssuer,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
	for _, method := range []jwt.SigningMethod{jwt.SigningMethodHS512, jwt.SigningMethodHS384} {
		tok := jwt.NewWithClaims(method, claims)
		signed, err := tok.SignedString(testSecret)
		if err != nil {
			t.Fatalf("sign with %s: %v", method.Alg(), err)
		}
		if _, _, err := ParseToken(testSecret, signed); err == nil {
			t.Fatalf("ParseToken accepted a token signed with %s", method.Alg())
		}
	}
}

func TestParseTokenRejectsBadClaims(t *testing.T) {
	now := time.Now()
	cases := map[string]jwt.RegisteredClaims{
		"missing subject":     {Issuer: tokenIssuer, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))},
		"non-numeric subject": {Subject: "alice", Issuer: tokenIssuer, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))},
		"zero subject":        {Subject: "0", Issuer: tokenIssuer, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))},
		"wrong issuer":        {Subject: "1", Issuer: "someone-else", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))},
		"missing expiry":      {Subject: "1", Issuer: tokenIssuer},
	}
	for name, claims := range cases {
		t.Run(name, func(t *testing.T) {
			signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testSecret)
			if err != nil {
				t.Fatalf("sign: %v", err)
			}
			if _, _, err := ParseToken(testSecret, signed); err == nil {
				t.Fatalf("ParseToken accepted claims with %s", name)
			}
		})
	}
}

func TestParseTokenMalformed(t *testing.T) {
	for _, token := range []string{"", "abc", "a.b.c", "Bearer x.y.z"} {
		if _, _, err := ParseToken(testSecret, token); err == nil {
			t.Errorf("ParseToken(%q) = nil error, want error", token)
		}
	}
}

func TestIssueTokenRejectsInvalidInput(t *testing.T) {
	if _, err := IssueToken(nil, time.Hour, 1, 0); err == nil {
		t.Fatalf("IssueToken accepted an empty secret")
	}
	if _, err := IssueToken(testSecret, time.Hour, 0, 0); err == nil {
		t.Fatalf("IssueToken accepted user id 0")
	}
}

func TestTokenSubjectIsUserID(t *testing.T) {
	token, err := IssueToken(testSecret, time.Hour, 12345, 0)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	parsed, err := jwt.ParseWithClaims(token, &jwt.RegisteredClaims{}, func(t *jwt.Token) (any, error) {
		return testSecret, nil
	})
	if err != nil {
		t.Fatalf("ParseWithClaims: %v", err)
	}
	claims := parsed.Claims.(*jwt.RegisteredClaims)
	if claims.Subject != strconv.FormatInt(12345, 10) {
		t.Fatalf("subject = %q, want 12345", claims.Subject)
	}
	if claims.Issuer != tokenIssuer {
		t.Fatalf("issuer = %q, want %q", claims.Issuer, tokenIssuer)
	}
	if claims.ExpiresAt == nil || time.Until(claims.ExpiresAt.Time) > 2*time.Hour {
		t.Fatalf("unexpected expiration: %v", claims.ExpiresAt)
	}
}
