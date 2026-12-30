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

// Common errors.
var (
	errInvalid    = &apiError{http.StatusUnauthorized, "Invalid token"}
	errBadRequest = &apiError{http.StatusBadRequest, "Bad request"}
	errInternal   = &apiError{http.StatusInternalServerError, "Internal server error"}
)
