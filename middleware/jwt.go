// Package middleware contains code that runs before the handlers:
// JWT authentication, role checks, security headers and login rate limiting.
package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// A JWT is three base64url parts joined by dots: header.payload.signature
// The signature is HMAC-SHA256(header.payload, secret). Anyone can READ the
// payload, but nobody can CHANGE it without the secret, because the signature
// would no longer match. That is why the role inside it can be trusted.

// Claims is the JSON payload of our session token.
type Claims struct {
	UserID   int    `json:"sub"` // "subject": who the token is about
	Role     string `json:"role"`
	Version  int    `json:"ver"` // must equal users.token_version
	IssuedAt int64  `json:"iat"`
	Expires  int64  `json:"exp"`
}

// Errors returned by ParseToken.
var (
	ErrTokenInvalid = errors.New("invalid token")
	ErrTokenExpired = errors.New("token expired")
)

var jwtHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

// CreateToken signs a token for a user that is valid for ttl.
func CreateToken(secret []byte, userID int, role string, version int, ttl time.Duration, now time.Time) (string, error) {
	payload, err := json.Marshal(Claims{
		UserID: userID, Role: role, Version: version,
		IssuedAt: now.Unix(), Expires: now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	unsigned := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(payload)
	return unsigned + "." + sign(secret, unsigned), nil
}

// ParseToken checks the signature FIRST (so we never trust unsigned data),
// then the expiry, and returns the claims.
func ParseToken(secret []byte, token string, now time.Time) (Claims, error) {
	var c Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != jwtHeader {
		// Only our exact header is accepted. This blocks the classic
		// "alg: none" attack where a token claims it needs no signature.
		return c, ErrTokenInvalid
	}
	// hmac.Equal compares in constant time, so timing cannot leak the signature.
	if !hmac.Equal([]byte(parts[2]), []byte(sign(secret, parts[0]+"."+parts[1]))) {
		return c, ErrTokenInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &c) != nil || c.UserID <= 0 {
		return c, ErrTokenInvalid
	}
	if now.Unix() >= c.Expires {
		return c, ErrTokenExpired
	}
	return c, nil
}

func sign(secret []byte, data string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
