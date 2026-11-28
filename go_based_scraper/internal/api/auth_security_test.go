// Tests for the auth verification hardening: JWT algorithm pinning (HS256 only),
// Google ID-token issuer/audience/expiry gates, Firebase ID-token verification
// via the official Admin SDK, and the unconfigured-Firebase fallback.
package api

import (
	"context"
	"errors"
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

// TestIsGoogleIssuer checks both accepted issuers (Google rotates between them)
// and rejects a forged issuer.
func TestIsGoogleIssuer(t *testing.T) {
	for _, iss := range []string{
		"https://accounts.google.com",
		"https://accounts.google.com/o/oauth22",
	} {
		if !isGoogleIssuer(iss) {
			t.Errorf("isGoogleIssuer(%q) = false, want true", iss)
		}
	}
	for _, iss := range []string{
		"https://evil.example.com",
		"https://accounts.google.com.evil.example.com",
		"accounts.google.com",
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
// issuer gate is covered without hitting Google's JWKS over the network.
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

// TestFirebaseUnconfiguredReturnsUnavailable proves that when no service account
// is configured, verification fails closed with 503 (unavailable) rather than
// 401 (invalid) or, worse, success.
func TestFirebaseUnconfiguredReturnsUnavailable(t *testing.T) {
	// Clear any cached app from other tests and unset every source.
	firebaseApp = nil
	firebaseAppErr = nil
	t.Setenv("FIREBASE_SERVICE_ACCOUNT_JSON", "")
	t.Setenv("FIREBASE_SERVICE_ACCOUNT_JSON_B64", "")

	uid, email, verified, apiErr := verifyFirebaseIDToken(context.Background(), "a.b.c")
	if apiErr == nil || apiErr.Status() != 503 {
		t.Fatalf("apiErr = %v, want 503 unconfigured", apiErr)
	}
	if uid != "" || email != "" || verified {
		t.Fatalf("unconfigured verification returned identity: uid=%q email=%q verified=%v", uid, email, verified)
	}
}

// TestFirebaseClaimHelpers checks the string/boolean claim readers used to pull
// email and email_verified out of the decoded SDK token.
func TestFirebaseClaimHelpers(t *testing.T) {
	if got := claimString(map[string]any{"email": "u@e.com"}, "email"); got != "u@e.com" {
		t.Errorf("claimString email = %q, want u@e.com", got)
	}
	if got := claimString(map[string]any{"email": 123}, "email"); got != "" {
		t.Errorf("claimString wrong-type = %q, want empty", got)
	}
	if got := claimString(map[string]any{}, "email"); got != "" {
		t.Errorf("claimString missing = %q, want empty", got)
	}
	if !claimBool(map[string]any{"email_verified": true}, "email_verified") {
		t.Error("claimBool true = false")
	}
	if claimBool(map[string]any{"email_verified": "yes"}, "email_verified") {
		t.Error("claimBool wrong-type should be false")
	}
	if claimBool(map[string]any{}, "email_verified") {
		t.Error("claimBool missing should be false")
	}
}
