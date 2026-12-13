package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// clockSkew is the accepted clock difference when validating tokens.
const clockSkew = 30 * time.Second

// ErrInvalidToken is returned for any access token that fails verification.
var ErrInvalidToken = errors.New("invalid or expired token")

// Claims are the access token claims: sub, iat, exp, jti and kid.
type Claims struct {
	jwt.RegisteredClaims
	KeyID string `json:"kid"`
}

// KeySet signs access tokens with one Ed25519 key and verifies tokens signed
// by any of its keys, selected by kid.
type KeySet struct {
	signKey ed25519.PrivateKey
	signKID string
	verify  map[string]ed25519.PublicKey
	now     func() time.Time
}

// NewKeySet builds a KeySet from a signing key and extra verification keys.
func NewKeySet(signing ed25519.PrivateKey, verifyOnly ...ed25519.PublicKey) *KeySet {
	pub, ok := signing.Public().(ed25519.PublicKey)
	if !ok {
		panic("ed25519 private key without public key")
	}
	ks := &KeySet{
		signKey: signing,
		signKID: KeyID(pub),
		verify:  map[string]ed25519.PublicKey{},
		now:     time.Now,
	}
	ks.verify[ks.signKID] = pub
	for _, k := range verifyOnly {
		ks.verify[KeyID(k)] = k
	}
	return ks
}

// LoadKeySet reads the signing key and optional verify-only keys from PEM files.
func LoadKeySet(signingFile string, verifyFiles []string) (*KeySet, error) {
	if signingFile == "" {
		return nil, errors.New("JWT_SIGNING_KEY_FILE is not set")
	}
	priv, pub, err := readEd25519PEM(signingFile)
	if err != nil {
		return nil, fmt.Errorf("JWT_SIGNING_KEY_FILE: %w", err)
	}
	if priv == nil {
		return nil, errors.New("JWT_SIGNING_KEY_FILE must contain an Ed25519 private key")
	}
	_ = pub
	var extra []ed25519.PublicKey
	for _, f := range verifyFiles {
		if f == "" {
			continue
		}
		_, p, err := readEd25519PEM(f)
		if err != nil {
			return nil, fmt.Errorf("JWT_VERIFY_KEY_FILES %s: %w", f, err)
		}
		extra = append(extra, p)
	}
	return NewKeySet(priv, extra...), nil
}

// readEd25519PEM parses a PKCS#8 private key or PKIX public key PEM file.
func readEd25519PEM(path string) (ed25519.PrivateKey, ed25519.PublicKey, error) {
	b, err := os.ReadFile(path) //nolint:gosec // The path comes from the operator's configuration.
	if err != nil {
		return nil, nil, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, nil, errors.New("no PEM block found")
	}
	switch block.Type {
	case "PRIVATE KEY":
		k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, nil, err
		}
		priv, ok := k.(ed25519.PrivateKey)
		if !ok {
			return nil, nil, errors.New("not an Ed25519 private key")
		}
		pub, _ := priv.Public().(ed25519.PublicKey)
		return priv, pub, nil
	case "PUBLIC KEY":
		k, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, nil, err
		}
		pub, ok := k.(ed25519.PublicKey)
		if !ok {
			return nil, nil, errors.New("not an Ed25519 public key")
		}
		return nil, pub, nil
	default:
		return nil, nil, fmt.Errorf("unsupported PEM block %q", block.Type)
	}
}

// KeyID derives a stable key id from a public key.
func KeyID(pub ed25519.PublicKey) string {
	h := sha256.Sum256(pub)
	return base64.RawURLEncoding.EncodeToString(h[:8])
}

// Issue creates a signed access token for the user.
func (ks *KeySet) Issue(userID uuid.UUID) (string, time.Time, error) {
	now := ks.now().UTC().Truncate(time.Second)
	exp := now.Add(AccessTokenTTL)
	jti := make([]byte, 16)
	if _, err := rand.Read(jti); err != nil {
		return "", time.Time{}, err
	}
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			ID:        hex.EncodeToString(jti),
		},
		KeyID: ks.signKID,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	tok.Header["kid"] = ks.signKID
	s, err := tok.SignedString(ks.signKey)
	if err != nil {
		return "", time.Time{}, err
	}
	return s, exp, nil
}

// Verify validates an access token and returns its subject.
func (ks *KeySet) Verify(token string) (uuid.UUID, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(token, &claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		k, ok := ks.verify[kid]
		if !ok {
			return nil, errors.New("unknown kid")
		}
		return k, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(clockSkew),
		jwt.WithTimeFunc(ks.now),
	)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return id, nil
}
