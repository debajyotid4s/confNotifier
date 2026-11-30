package api

import (
	"context"
	"net/http"
)

// verifyGoogle verifies a Google ID token and returns its subject and email.
// The dev bypass (GOOGLE_AUTH_DISABLE) has been removed: every token is
// server-side verified (signature, issuer, audience, expiry) in production and
// development alike.
func (s *Server) verifyGoogle(ctx context.Context, token string) (sub, email string, err *apiError) {
	audience := getenvDefault("WEB_CLIENT_ID", getenvDefault("GOOGLE_CLIENT_ID", ""))
	if audience == "" {
		return "", "", &apiError{http.StatusServiceUnavailable, "Google sign-in is not configured"}
	}
	sub, email, verr := verifyGoogleIDToken(ctx, token, audience)
	if verr != nil {
		return "", "", &apiError{http.StatusUnauthorized, "Invalid Google token"}
	}
	return sub, email, nil
}
