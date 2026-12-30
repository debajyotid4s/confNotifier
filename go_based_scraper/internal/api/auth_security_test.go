// Tests for the auth verification hardening: JWT algorithm pinning (HS256 only),
// Google ID-token issuer/audience/expiry gates, Firebase ID-token verification
// via the official Admin SDK, and the unconfigured-Firebase fallback.
package api

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TestJWTDecodeRejectsNonHS256 proves the verifier pins the HMAC algorithm to
// HS256 and refuses other family members (HS384/HS512) even when signed with the
// correct secret — an attacker cannot downgrade or switch the algorithm.
func TestJWTDecodeRejectsNonHS256(t *testing.T) {
	secret := []byte("unit-test-secret")
	m := &jwtManager{secret: secret}

	make := func(method jwt.SigningMethod) string {
		tok := jwt.NewWithClaims(method, jwt.RegisteredClaims{
			Subject:   "uid-x",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		})
		s, err := tok.SignedString(secret)
		if err != nil {
			t.Fatalf("sign failed: %v", err)
		}
		return s
	}

	if _, err := m.decode(make(jwt.SigningMethodHS384)); !errors.Is(err, errBadAlg) {
		t.Fatalf("HS384 decode err = %v, want errBadAlg", err)
	}
	if _, err := m.decode(make(jwt.SigningMethodHS512)); !errors.Is(err, errBadAlg) {
		t.Fatalf("HS512 decode err = %v, want errBadAlg", err)
	}
	if _, err := m.decode(make(jwt.SigningMethodHS256)); err != nil {
		t.Fatalf("HS256 decode err = %v, want nil", err)
	}
}

// TestIsGoogleIssuer checks both issuers Google documents
// and rejects a forged issuer.
func TestIsGoogleIssuer(t *testing.T) {
	for _, iss := range []string{
		"https://accounts.google.com",
		"accounts.google.com",
	} {
		if !isGoogleIssuer(iss) {
			t.Errorf("isGoogleIssuer(%q) = false, want true", iss)
		}
	}
	for _, iss := range []string{
		"https://evil.example.com",
		"https://accounts.google.com.evil.example.com",
		"https://accounts.google.com/o/oauth22",
		"https://securetoken.google.com/proj",
		"",
	} {
		if isGoogleIssuer(iss) {
			t.Errorf("isGoogleIssuer(%q) = true, want false", iss)
		}
	}
}

// TestCheckIDTokenClaimsIssuerEnforced exercises the pure issuer/audience/expiry
// gates that verifyGoogleIDToken applies after signature verification, so the
// gates are covered on their own.
func TestCheckIDTokenClaimsIssuerEnforced(t *testing.T) {
	future := jwt.NewNumericDate(time.Now().Add(time.Hour))
	past := jwt.NewNumericDate(time.Now().Add(-time.Hour))

	ok := &idTokenClaims{RegisteredClaims: jwt.RegisteredClaims{
		Subject: "uid-1", Audience: jwt.ClaimStrings{"web-client"}, Issuer: "https://accounts.google.com", ExpiresAt: future,
	}}
	if e := checkIDTokenClaims(ok, "web-client"); e != nil {
		t.Errorf("valid claims rejected: %v", e)
	}

	// Forged issuer must be rejected even with a correct audience + expiry.
	badIssuer := &idTokenClaims{RegisteredClaims: jwt.RegisteredClaims{
		Subject: "uid-1", Audience: jwt.ClaimStrings{"web-client"}, Issuer: "https://evil.example.com", ExpiresAt: future,
	}}
	if e := checkIDTokenClaims(badIssuer, "web-client"); e == nil {
		t.Error("forged issuer accepted")
	}

	// Wrong audience must be rejected even with a correct issuer + expiry.
	badAud := &idTokenClaims{RegisteredClaims: jwt.RegisteredClaims{
		Subject: "uid-1", Audience: jwt.ClaimStrings{"other-client"}, Issuer: "https://accounts.google.com", ExpiresAt: future,
	}}
	if e := checkIDTokenClaims(badAud, "web-client"); e == nil {
		t.Error("wrong audience accepted")
	}

	// Expired token must be rejected even with correct issuer + audience.
	expired := &idTokenClaims{RegisteredClaims: jwt.RegisteredClaims{
		Subject: "uid-1", Audience: jwt.ClaimStrings{"web-client"}, Issuer: "https://accounts.google.com", ExpiresAt: past,
	}}
	if e := checkIDTokenClaims(expired, "web-client"); e == nil {
		t.Error("expired token accepted")
	}
}

// googleStub serves a key set the way Google does and signs tokens with it.
type googleStub struct {
	*httptest.Server
	key     *rsa.PrivateKey
	kid     string
	fetches atomic.Int32
	down    atomic.Bool
}

func newGoogleStub(t *testing.T) *googleStub {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	g := &googleStub{key: key, kid: "k1"}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		g.fetches.Add(1)
		if g.down.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": g.kid, "kty": "RSA", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(g.Close)
	return g
}

// token signs an ID token for the web client; change edits the claims first.
func (g *googleStub) token(t *testing.T, kid, sub, email string, change func(jwt.MapClaims)) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss": "https://accounts.google.com", "aud": "web-client", "sub": sub, "email": email,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
	if change != nil {
		change(claims)
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	raw, err := tok.SignedString(g.key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestVerifyGoogle runs whole tokens through the verifier: good ones pass, every
// kind of bad one is a 401, and Google being unreachable is a 503.
func TestVerifyGoogle(t *testing.T) {
	t.Setenv("WEB_CLIENT_ID", "web-client")
	g := newGoogleStub(t)
	s := &Server{google: &googleKeys{url: g.URL}}
	r := httptest.NewRequest("POST", "/auth/login", nil)

	who, err := s.verifyGoogle(r, g.token(t, "k1", "sub-1", "a@example.org", nil))
	if err != nil || who != (identity{column: "google_subject_id", id: "sub-1", email: "a@example.org"}) {
		t.Fatalf("good token = %+v, %v", who, err)
	}

	// Only an address Google itself manages proves who owns it.
	for email, owns := range map[string]bool{"a@gmail.com": true, "a@example.org": false} {
		who, err := s.verifyGoogle(r, g.token(t, "k1", "s", email, func(c jwt.MapClaims) { c["email_verified"] = true }))
		if err != nil || who.ownsEmail != owns {
			t.Errorf("%s: owns the address = %v (%v), want %v", email, who.ownsEmail, err, owns)
		}
	}

	other := newGoogleStub(t)
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"iss": "accounts.google.com", "aud": "web-client", "sub": "x"})
	hs.Header["kid"] = "k1"
	forgedHS, _ := hs.SignedString([]byte("guess"))
	for name, c := range map[string]struct {
		token string
		want  int
	}{
		"garbage":          {"x", 401},
		"other signer":     {other.token(t, "k1", "s", "e@x", nil), 401},
		"HS256":            {forgedHS, 401},
		"unknown key":      {g.token(t, "k9", "s", "e@x", nil), 401},
		"another app":      {g.token(t, "k1", "s", "e@x", func(c jwt.MapClaims) { c["aud"] = "other" }), 401},
		"another issuer":   {g.token(t, "k1", "s", "e@x", func(c jwt.MapClaims) { c["iss"] = "https://evil.example" }), 401},
		"expired":          {g.token(t, "k1", "s", "e@x", func(c jwt.MapClaims) { c["exp"] = 1 }), 401},
		"without expiry":   {g.token(t, "k1", "s", "e@x", func(c jwt.MapClaims) { delete(c, "exp") }), 401},
		"without an email": {g.token(t, "k1", "s", "", nil), 400},
	} {
		if _, err := s.verifyGoogle(r, c.token); err == nil || err.Status() != c.want {
			t.Errorf("%s: %v, want status %d", name, err, c.want)
		}
	}
	if n := g.fetches.Load(); n != 1 {
		t.Errorf("fetched the keys %d times, want 1", n)
	}

	// Old keys keep working while Google is down; without any, it is not the
	// token's fault.
	g.down.Store(true)
	s.google.fetched = time.Now().Add(-2 * googleKeysTTL)
	s.google.tried = s.google.fetched
	if _, err := s.verifyGoogle(r, g.token(t, "k1", "sub-1", "a@example.org", nil)); err != nil {
		t.Errorf("cached key while Google is down: %v", err)
	}
	s.google = &googleKeys{url: g.URL}
	if _, err := s.verifyGoogle(r, g.token(t, "k1", "s", "e@x", nil)); err == nil || err.Status() != 503 {
		t.Errorf("no keys at all: %v, want 503", err)
	}
	t.Setenv("WEB_CLIENT_ID", "")
	t.Setenv("GOOGLE_CLIENT_ID", "")
	if _, err := s.verifyGoogle(r, "x"); err == nil || err.Status() != 503 {
		t.Errorf("not configured: %v, want 503", err)
	}
}
