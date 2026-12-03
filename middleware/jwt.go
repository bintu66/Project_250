package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"time"
)

// JWTClaims represents the JSON payload stored inside the session JWT.
type JWTClaims struct {
	Sub      int    `json:"sub"`
	Username string `json:"username"`
	Role     string `json:"role"`
	RefID    int    `json:"ref_id"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

func jwtSecret() []byte {
	if s := os.Getenv("JWT_SECRET"); s != "" {
		return []byte(s)
	}
	return []byte("schoolos-jwt-dev-secret-key")
}

func signHS256(signingInput string) string {
	mac := hmac.New(sha256.New, jwtSecret())
	mac.Write([]byte(signingInput))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// CreateJWT generates a standard 3-part HS256 JSON Web Token (header.payload.signature).
func CreateJWT(u UserInfo, ttl time.Duration) (string, error) {
	headerBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}

	now := time.Now().Unix()
	claims := JWTClaims{
		Sub:      u.ID,
		Username: u.Username,
		Role:     u.Role,
		RefID:    u.RefID,
		Iat:      now,
		Exp:      now + int64(ttl.Seconds()),
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	headerPart := base64.RawURLEncoding.EncodeToString(headerBytes)
	payloadPart := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := headerPart + "." + payloadPart
	signaturePart := signHS256(signingInput)

	return signingInput + "." + signaturePart, nil
}

// VerifyJWT validates an HS256 JWT's structure, HMAC signature, and expiration timestamp.
func VerifyJWT(token string) (UserInfo, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return UserInfo{}, false
	}

	signingInput := parts[0] + "." + parts[1]
	expectedSig := signHS256(signingInput)
	if !hmac.Equal([]byte(parts[2]), []byte(expectedSig)) {
		return UserInfo{}, false
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return UserInfo{}, false
	}
	var hdr jwtHeader
	if json.Unmarshal(headerBytes, &hdr) != nil || hdr.Alg != "HS256" {
		return UserInfo{}, false
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return UserInfo{}, false
	}
	var claims JWTClaims
	if json.Unmarshal(payloadBytes, &claims) != nil || claims.Sub <= 0 {
		return UserInfo{}, false
	}

	if time.Now().Unix() >= claims.Exp {
		return UserInfo{}, false
	}

	return UserInfo{
		ID:       claims.Sub,
		Username: claims.Username,
		Role:     claims.Role,
		RefID:    claims.RefID,
	}, true
}
