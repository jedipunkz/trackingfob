package auth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format %q", h)
	}
	ok, err := VerifyPassword("correct horse battery staple", h)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword(correct) = %v, %v", ok, err)
	}
	ok, err = VerifyPassword("wrong password!!", h)
	if err != nil || ok {
		t.Fatalf("VerifyPassword(wrong) = %v, %v", ok, err)
	}
	h2, _ := HashPassword("correct horse battery staple")
	if h == h2 {
		t.Fatal("hashes must be salted")
	}
	if _, err := VerifyPassword("x", "$bcrypt$foo"); err == nil {
		t.Fatal("expected ErrInvalidHash")
	}
	if ok, err := VerifyPassword("anything at all", DummyHash); err != nil || ok {
		t.Fatalf("DummyHash must be a valid non-matching hash: %v %v", ok, err)
	}
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		pw string
		ok bool
	}{
		{strings.Repeat("a", 11), false},
		{strings.Repeat("a", 12), true},
		{strings.Repeat("あ", 12), true},
		{strings.Repeat("a", 128), true},
		{strings.Repeat("a", 129), false},
	}
	for _, tt := range tests {
		if err := ValidatePassword(tt.pw); (err == nil) != tt.ok {
			t.Errorf("ValidatePassword(len %d) err = %v, want ok=%v", len(tt.pw), err, tt.ok)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	got, err := NormalizeEmail("  Alice@Example.COM ")
	if err != nil || got != "alice@example.com" {
		t.Fatalf("NormalizeEmail = %q, %v", got, err)
	}
	for _, bad := range []string{"", "no-at", "a@", "@b", "Alice <a@b.c>", strings.Repeat("a", 250) + "@b.cd"} {
		if _, err := NormalizeEmail(bad); err == nil {
			t.Errorf("NormalizeEmail(%q) succeeded", bad)
		}
	}
}

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestJWTIssueVerify(t *testing.T) {
	ks := NewKeySet(newKey(t))
	uid := uuid.New()
	tok, exp, err := ks.Issue(uid)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(exp); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("exp in %v, want ~15m", d)
	}
	got, err := ks.Verify(tok)
	if err != nil || got != uid {
		t.Fatalf("Verify = %v, %v", got, err)
	}
	// Claims carry sub, iat, exp, jti and kid.
	parsed, _, err := jwt.NewParser().ParseUnverified(tok, jwt.MapClaims{})
	if err != nil {
		t.Fatal(err)
	}
	mc := parsed.Claims.(jwt.MapClaims)
	for _, k := range []string{"sub", "iat", "exp", "jti", "kid"} {
		if _, ok := mc[k]; !ok {
			t.Errorf("claim %q missing", k)
		}
	}
	if parsed.Header["alg"] != "EdDSA" || parsed.Header["kid"] == nil {
		t.Errorf("header = %v", parsed.Header)
	}
}

func TestJWTRejects(t *testing.T) {
	key := newKey(t)
	ks := NewKeySet(key)
	uid := uuid.New()

	// Expired beyond the 30s leeway.
	ks.now = func() time.Time { return time.Now().Add(-16 * time.Minute) }
	old, _, _ := ks.Issue(uid)
	ks.now = time.Now
	if _, err := ks.Verify(old); err == nil {
		t.Error("expired token accepted")
	}
	// Expired within the leeway is accepted.
	ks.now = func() time.Time { return time.Now().Add(-15*time.Minute - 10*time.Second) }
	recent, _, _ := ks.Issue(uid)
	ks.now = time.Now
	if _, err := ks.Verify(recent); err != nil {
		t.Errorf("token within leeway rejected: %v", err)
	}

	// Signed by an unknown key.
	other := NewKeySet(newKey(t))
	foreign, _, _ := other.Issue(uid)
	if _, err := ks.Verify(foreign); err == nil {
		t.Error("token from unknown key accepted")
	}

	// HS256 using the public key bytes as secret (alg confusion).
	pub := key.Public().(ed25519.PublicKey)
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": uid.String(), "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
	})
	hs.Header["kid"] = KeyID(pub)
	hsTok, _ := hs.SignedString([]byte(pub))
	if _, err := ks.Verify(hsTok); err == nil {
		t.Error("HS256 token accepted")
	}

	// alg=none.
	none := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{"sub": uid.String(), "exp": time.Now().Add(time.Minute).Unix()})
	none.Header["kid"] = KeyID(pub)
	noneTok, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := ks.Verify(noneTok); err == nil {
		t.Error("alg=none token accepted")
	}

	// Missing exp.
	noExp := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{"sub": uid.String()})
	noExp.Header["kid"] = KeyID(pub)
	noExpTok, _ := noExp.SignedString(key)
	if _, err := ks.Verify(noExpTok); err == nil {
		t.Error("token without exp accepted")
	}

	// Tampered payload.
	good, _, _ := ks.Issue(uid)
	parts := strings.Split(good, ".")
	parts[1] = parts[1][:len(parts[1])-2] + "AA"
	if _, err := ks.Verify(strings.Join(parts, ".")); err == nil {
		t.Error("tampered token accepted")
	}
}

func TestJWTKeyRotation(t *testing.T) {
	oldKey, newK := newKey(t), newKey(t)
	oldTok, _, _ := NewKeySet(oldKey).Issue(uuid.New())
	ks := NewKeySet(newK, oldKey.Public().(ed25519.PublicKey))
	if _, err := ks.Verify(oldTok); err != nil {
		t.Fatalf("token of verify-only key rejected: %v", err)
	}
}

func TestLoadKeySet(t *testing.T) {
	dir := t.TempDir()
	key := newKey(t)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	privPath := filepath.Join(dir, "priv.pem")
	_ = os.WriteFile(privPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)
	other := newKey(t)
	pubDER, _ := x509.MarshalPKIXPublicKey(other.Public())
	pubPath := filepath.Join(dir, "pub.pem")
	_ = os.WriteFile(pubPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), 0o600)

	ks, err := LoadKeySet(privPath, []string{pubPath})
	if err != nil {
		t.Fatal(err)
	}
	if len(ks.verify) != 2 {
		t.Fatalf("verify keys = %d, want 2", len(ks.verify))
	}
	if _, err := LoadKeySet(pubPath, nil); err == nil {
		t.Error("public key accepted as signing key")
	}
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	rsaDER, _ := x509.MarshalPKCS8PrivateKey(rsaKey)
	rsaPath := filepath.Join(dir, "rsa.pem")
	_ = os.WriteFile(rsaPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: rsaDER}), 0o600)
	if _, err := LoadKeySet(rsaPath, nil); err == nil {
		t.Error("RSA key accepted")
	}
}

func TestRefreshTokenAndInviteCode(t *testing.T) {
	tok, h, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 43 || !bytes.Equal(h, HashRefreshToken(tok)) || len(h) != 32 {
		t.Fatalf("token %q hash %x", tok, h)
	}
	tok2, _, _ := NewRefreshToken()
	if tok == tok2 {
		t.Fatal("tokens must be random")
	}
	code, ch, err := NewInviteCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 26 || strings.ToUpper(code) != code {
		t.Fatalf("code %q", code)
	}
	if !bytes.Equal(ch, HashInviteCode(strings.ToLower(code[:4])+"-"+code[4:]+" ")) {
		t.Fatal("invite code normalization failed")
	}
}

func TestIPLimiter(t *testing.T) {
	l := NewIPLimiter(10, time.Minute)
	now := time.Unix(1_000_000, 0)
	l.now = func() time.Time { return now }
	for i := range 10 {
		if !l.Allow("1.2.3.4") {
			t.Fatalf("request %d denied", i)
		}
	}
	if l.Allow("1.2.3.4") {
		t.Fatal("11th request allowed")
	}
	if !l.Allow("5.6.7.8") {
		t.Fatal("other IP denied")
	}
	now = now.Add(6 * time.Second)
	if !l.Allow("1.2.3.4") {
		t.Fatal("token not refilled after 6s")
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16")}
	tests := []struct {
		name, remote, xff string
		trusted           []netip.Prefix
		want              string
	}{
		{"no proxy", "203.0.113.9:5555", "", trusted, "203.0.113.9"},
		{"untrusted peer ignores header", "203.0.113.9:5555", "1.1.1.1", trusted, "203.0.113.9"},
		{"trusted peer uses rightmost", "172.18.0.3:5555", "6.6.6.6, 198.51.100.7", trusted, "198.51.100.7"},
		{"default trusts nobody", "172.18.0.3:5555", "198.51.100.7", nil, "172.18.0.3"},
		{"garbage header falls back", "172.18.0.3:5555", "nonsense", trusted, "172.18.0.3"},
		{"ipv6 peer", "[2001:db8::1]:443", "", trusted, "2001:db8::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClientIP(tt.remote, tt.xff, tt.trusted); got != tt.want {
				t.Errorf("ClientIP = %q, want %q", got, tt.want)
			}
		})
	}
}
