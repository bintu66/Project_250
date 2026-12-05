// Package middleware runs before the handlers: jwt login, roles,
// security headers and the login limiter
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

// jwt = header.payload.signature (base64url).
// signature = HMAC-SHA256(header.payload, secret).
// anyone can read the payload but cant change it without the secret,
// so we can trust the role inside it

// Claims = what is inside our token
type Claims struct {
	UserID   int    `json:"sub"` // user id
	Role     string `json:"role"`
	Version  int    `json:"ver"` // must be same as users.token_version
	IssuedAt int64  `json:"iat"`
	Expires  int64  `json:"exp"`
}

var (
	ErrTokenInvalid = errors.New("invalid token")
	ErrTokenExpired = errors.New("token expired")
)

var jwtHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

// CreateToken makes a signed token, valid for ttl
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

// ParseToken checks the signature FIRST, then expiry
func ParseToken(secret []byte, token string, now time.Time) (Claims, error) {
	var c Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != jwtHeader {
		// only our own header is ok. stops the "alg: none" trick
		return c, ErrTokenInvalid
	}
	// constant time compare, so timing doesnt leak anything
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
