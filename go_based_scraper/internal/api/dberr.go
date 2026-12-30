// Database error classification (pgx / pgconn).
package api

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Postgres error codes the handlers act on.
const (
	pgForeignKeyViolation = "23503"
	pgUniqueViolation     = "23505"
)

// isNotFound reports whether err is "no rows in result set".
func isNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

func isUniqueViolation(err error) bool { return pgErrorCode(err) == pgUniqueViolation }

func isForeignKeyViolation(err error) bool { return pgErrorCode(err) == pgForeignKeyViolation }

func pgErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// isUnavailable reports whether the database could not be reached or had no
// capacity, as opposed to rejecting the query: trying again later may work.
func isUnavailable(err error) bool {
	var connectErr *pgconn.ConnectError
	var netErr net.Error
	if errors.As(err, &connectErr) || errors.As(err, &netErr) || pgconn.SafeToRetry(err) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	if code := pgErrorCode(err); len(code) == 5 {
		switch code[:2] {
		case "08", "53", "57": // connection, resources, shutdown or timeout
			return true
		}
	}
	return false
}

// writeDBError logs a failed database call and answers 503 when the database is
// unavailable, 500 otherwise. A failure is never shown as an empty result: the
// app would tell its user that there are no conferences.
func writeDBError(w http.ResponseWriter, what string, err error) {
	logDBError(what, err)
	if isUnavailable(err) {
		writeError(w, http.StatusServiceUnavailable, "Service temporarily unavailable — try again")
		return
	}
	writeError(w, http.StatusInternalServerError, "Internal server error")
}

func logDBError(what string, err error) { log.Printf("%s: %v", what, err) }
