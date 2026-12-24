package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const tokenIssuer = "snow-english"

// tokenClaims are the claims carried by issued tokens: the registered claims
// plus "ver", the user's token_version at issue time. A token is only accepted
// while the user's token_version still equals "ver", so a password change can
// invalidate every token issued before it. Tokens issued before the claim
// existed have no "ver" and therefore count as version 0.
type tokenClaims struct {
	jwt.RegisteredClaims
	Ver int `json:"ver"`
}

// IssueToken signs an HS256 JWT for userID. The user id is carried in "sub"
// and tokenVersion in "ver" (see tokenClaims).
func IssueToken(secret []byte, ttl time.Duration, userID int64, tokenVersion int) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("empty jwt secret")
	}
	if userID <= 0 {
		return "", errors.New("invalid user id")
	}
	now := time.Now().UTC()
	claims := tokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    tokenIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		Ver: tokenVersion,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims)
	return token.SignedString(secret)
}

// ParseToken verifies signature (HS256 only), issuer and expiration, and
// returns the user id from "sub" together with the token version from "ver".
// A token without "ver" yields version 0.
func ParseToken(secret []byte, tokenString string) (int64, int, error) {
	if len(secret) == 0 {
		return 0, 0, errors.New("empty jwt secret")
	}
	if tokenString == "" {
		return 0, 0, errors.New("empty token")
	}
	claims := &tokenClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %s", t.Method.Alg())
		}
		return secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(tokenIssuer), jwt.WithExpirationRequired())
	if err != nil {
		return 0, 0, err
	}
	if !token.Valid {
		return 0, 0, errors.New("invalid token")
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, 0, errors.New("invalid token subject")
	}
	return id, claims.Ver, nil
}

// ValidTokenVersion reports whether the "ver" claim of a token matches the
// token_version currently stored for the user. A password change advances the
// stored version, so every token issued before it is rejected.
func ValidTokenVersion(tokenVersion, userVersion int) bool {
	return tokenVersion == userVersion
}
