// Login response shape + Postgres constraint helpers.
// Split out of auth_users.go so each file stays small.
package api

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// loginResponse is the POST /auth/login body.
func loginResponse(token, uid, username, email string) map[string]any {
	return map[string]any{
		"token": token,
		"user": map[string]any{
			"id":       uid,
			"username": username,
			"email":    email,
		},
	}
}

// containsConstraint reports whether the Postgres constraint name for a unique
// violation mentions want (e.g. "email" matches users_email_key).
func containsConstraint(err error, want string) bool {
	return strings.Contains(strings.ToLower(constraintName(err)), want)
}

// constraintName extracts the violating constraint name, or "".
func constraintName(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}
