// Firebase ID token verification built on the official Firebase Admin SDK.
//
// The SDK verifies the signature against the securetoken x509 certificate
// endpoint (keyed by the reserved securetoken service account, not the
// project's service-account email), and enforces the issuer
// (https://securetoken.google.com/<pid>), audience (project ID), expiry and
// issued-at claims. We layer two extra checks on top that the SDK does not:
// the token must carry an `auth_time` claim (a real sign-in event) and a
// non-empty `uid`. This replaces the previous hand-rolled verifier, which
// fetched certificates by service-account email and only checked signature,
// audience and expiry.
package api

import (
	"context"
	"net/http"
)

// firebaseInvalid is a rejected/invalid Firebase token (401).
var firebaseInvalid = &apiError{http.StatusUnauthorized, "Invalid Firebase token"}

// firebaseUnavailable means we could not verify (503).
var firebaseUnavailable = &apiError{http.StatusServiceUnavailable, "Firebase verification unavailable"}

// verifyFirebaseIDToken verifies a Firebase ID token and returns its uid, email,
// and email-verified flag.
func verifyFirebaseIDToken(ctx context.Context, token string) (uid, email string, verified bool, apiErr *apiError) {
	app, err := newFirebaseApp()
	if err != nil {
		return "", "", false, firebaseUnavailable
	}
	client, err := app.Auth(ctx)
	if err != nil {
		return "", "", false, firebaseUnavailable
	}
	tok, err := client.VerifyIDToken(ctx, token)
	if err != nil {
		return "", "", false, firebaseInvalid
	}
	// A real Firebase ID token always carries auth_time (the sign-in instant).
	// Its absence indicates a forged or non-ID token.
	if tok.AuthTime == 0 {
		return "", "", false, firebaseInvalid
	}
	if tok.UID == "" {
		return "", "", false, firebaseInvalid
	}
	email = claimString(tok.Claims, "email")
	verified = claimBool(tok.Claims, "email_verified")
	return tok.UID, email, verified, nil
}

// claimString reads a string claim, returning "" when absent or wrong-typed.
func claimString(claims map[string]any, key string) string {
	v, ok := claims[key].(string)
	if !ok {
		return ""
	}
	return v
}

// claimBool reads a boolean claim, returning false when absent or wrong-typed.
func claimBool(claims map[string]any, key string) bool {
	v, ok := claims[key].(bool)
	return ok && v
}
