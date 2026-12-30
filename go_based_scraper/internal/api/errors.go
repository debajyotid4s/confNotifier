// Typed API errors for concise handler error responses.
package api

import (
	"net/http"
)

// apiError is an error with an HTTP status and detail message.
type apiError struct {
	status int
	detail string
}

func (e *apiError) Error() string { return e.detail }

func (e *apiError) Status() int { return e.status }

// errInvalid is a missing, forged, expired or revoked token.
var errInvalid = &apiError{http.StatusUnauthorized, "Invalid or revoked token"}

// writeError writes the one error shape every endpoint uses.
func writeError(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]any{"detail": detail})
}
