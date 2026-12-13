package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"strings"
	"time"
)

// Lifetimes (docs/design.md 4.2, 4.2.1).
const (
	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 30 * 24 * time.Hour
	InviteTTL       = 7 * 24 * time.Hour
)

var inviteEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewRefreshToken returns a random 256-bit token and its SHA-256 hash.
// Only the hash is stored.
func NewRefreshToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashRefreshToken(token), nil
}

// HashRefreshToken returns the SHA-256 hash of a refresh token.
func HashRefreshToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NewInviteCode returns a random 128-bit invite code (base32) and its hash.
func NewInviteCode() (code string, hash []byte, err error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	code = inviteEncoding.EncodeToString(b)
	return code, HashInviteCode(code), nil
}

// HashInviteCode normalizes a user-typed code (case, spaces, hyphens) and
// returns its SHA-256 hash.
func HashInviteCode(code string) []byte {
	c := strings.ToUpper(code)
	c = strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, c)
	h := sha256.Sum256([]byte(c))
	return h[:]
}
