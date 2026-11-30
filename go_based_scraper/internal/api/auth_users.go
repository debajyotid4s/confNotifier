package api

import (
	"confnotifier/internal/store"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// upsertUser finds or creates the user for a verified identity, then issues a JWT.
func (s *Server) upsertUser(ctx context.Context, w http.ResponseWriter, col, val, email string, body loginIn, ip, ua string) {
	for attempt := 0; attempt < 10; attempt++ {
		uid, username, dbEmail, deletedAt, found, uerr := s.findUser(ctx, col, val)
		if uerr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "auth failed"})
			return
		}
		if found {
			if deletedAt != nil {
				graceEnd := (*deletedAt).Add(gracePeriodDays * 24 * time.Hour)
				if rem := time.Until(graceEnd).Seconds(); rem > 0 {
					daysSince := math.Floor(time.Until(*deletedAt).Hours() / 24)
					remainingDays := int(math.Ceil(rem / 86400))
					writeJSON(w, http.StatusForbidden, map[string]any{
						"detail": fmt.Sprintf("Account was deleted %.0f day(s) ago. Try again in %d day(s).", daysSince, remainingDays),
					})
					return
				}
				// Grace expired: reactivate.
				if err := s.reactivate(ctx, uid); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "auth failed"})
					return
				}
			}
			if err := s.updateLoginInfo(ctx, uid, body, ip, ua); err != nil {
				// Non-fatal: continue to token issue.
			}
			s.recordLoginEvent(uid, body, ip, ua)
			s.writeLogin(w, uid, username, dbEmail)
			return
		}
		uid, username, ierr := s.createUser(ctx, col, val, email, body, ip, ua)
		if ierr != nil {
			if ierr == errEmailConflict {
				writeJSON(w, http.StatusConflict, map[string]any{"detail": "Email already in use with another provider — use original sign-in method"})
				return
			}
			if ierr == errUsernameCollision {
				continue // retry with a fresh username
			}
			if ierr == errRetryOuter {
				continue // a concurrent insert won the race; re-find the user
			}
			writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "auth failed"})
			return
		}
		s.writeLogin(w, uid, username, email)
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "Could not generate unique username"})
}

// errEmailConflict / errUsernameCollision / errRetryOuter are sentinel errors
// distinguishing unique-violation causes on user insert.
var (
	errEmailConflict     = &apiError{0, "email"}
	errUsernameCollision = &apiError{0, "username"}
	errRetryOuter        = &apiError{0, "retry-outer"}
)

// findUser looks up a user by the provider column, returning identity fields and
// whether a row exists.
func (s *Server) findUser(ctx context.Context, col, val string) (uid, username, email string, deletedAt *time.Time, found bool, err error) {
	var del *time.Time
	row := s.pool.QueryRow(ctx,
		"SELECT id, username, email, deleted_at FROM users WHERE "+col+" = $1", val)
	scanErr := row.Scan(&uid, &username, &email, &del)
	if scanErr != nil {
		if isNotFound(scanErr) {
			return "", "", "", nil, false, nil
		}
		return "", "", "", nil, false, errInternal
	}
	return uid, username, email, del, true, nil
}

// reactivate clears the soft-delete marker.
func (s *Server) reactivate(ctx context.Context, uid string) error {
	_, err := s.pool.Exec(ctx, "UPDATE users SET deleted_at = NULL WHERE id = $1", uid)
	return err
}

// updateLoginInfo records the latest login metadata (non-fatal on failure).
func (s *Server) updateLoginInfo(ctx context.Context, uid string, body loginIn, ip, ua string) error {
	_, err := s.pool.Exec(ctx,
		"UPDATE users SET last_login_at = now(), last_login_ip = $1, ip_address = $1, "+
			"phone_model = COALESCE($2, phone_model), user_agent = $3, "+
			"device_info = COALESCE($4, device_info) WHERE id = $5",
		ip, body.PhoneModel, ua, body.DeviceInfo, uid)
	return err
}

// recordLoginEvent appends a login-history row (best effort).
func (s *Server) recordLoginEvent(uid string, body loginIn, ip, ua string) {
	_, err := s.pool.Exec(context.Background(),
		"INSERT INTO login_events (user_id, ip_address, user_agent, phone_model, device_info) "+
			"VALUES ($1,$2,$3,$4,$5)",
		uid, ip, ua, body.PhoneModel, body.DeviceInfo)
	if err != nil {
		log.Printf("login_events insert failed: %v", err)
	}
}

// createUser inserts a single new user row with one generated username. It
// returns a sentinel error to steer the caller: errUsernameCollision retries the
// insert with a fresh name, errEmailConflict maps to 409, and errRetryOuter
// signals a concurrent insert won the lookup_col race so the outer loop should
// re-find the existing row.
func (s *Server) createUser(ctx context.Context, col, val, email string, body loginIn, ip, ua string) (uid, username string, err *apiError) {
	candidate := generateUsernameCandidate()
	var newUID, newUsername string
	ierr := s.pool.QueryRow(ctx,
		"INSERT INTO users ("+col+", email, username, phone_model, ip_address, user_agent, device_info, last_login_at, last_login_ip) "+
			"VALUES ($1,$2,$3,$4,$5,$6,$7, now(), $8) RETURNING id, username",
		val, email, candidate, body.PhoneModel, ip, ua, body.DeviceInfo, ip).Scan(&newUID, &newUsername)
	if ierr == nil {
		return newUID, newUsername, nil
	}
	if !isUniqueViolation(ierr) {
		return "", "", errInternal
	}
	switch {
	case containsConstraint(ierr, "email"):
		return "", "", errEmailConflict
	case containsConstraint(ierr, "username"):
		// Collision: try a couple more names, then give up to the outer loop.
		for i := 0; i < 2; i++ {
			candidate = generateUsernameCandidate()
			ierr = s.pool.QueryRow(ctx,
				"INSERT INTO users ("+col+", email, username, phone_model, ip_address, user_agent, device_info, last_login_at, last_login_ip) "+
					"VALUES ($1,$2,$3,$4,$5,$6,$7, now(), $8) RETURNING id, username",
				val, email, candidate, body.PhoneModel, ip, ua, body.DeviceInfo, ip).Scan(&newUID, &newUsername)
			if ierr == nil {
				return newUID, newUsername, nil
			}
			if !isUniqueViolation(ierr) {
				break
			}
			if containsConstraint(ierr, "username") {
				continue
			}
			return "", "", errRetryOuter
		}
		return "", "", errUsernameCollision
	default:
		return "", "", errRetryOuter
	}
}

// writeLogin issues the JWT and writes the login response.
func (s *Server) writeLogin(w http.ResponseWriter, uid, username, email string) {
	tv, err := store.ReadTokenVersion(context.Background(), s.pool, uid)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "auth failed"})
		return
	}
	token, err := s.jwt.create(uid, email, tv)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "auth failed"})
		return
	}
	writeJSON(w, http.StatusOK, loginResponse(token, uid, username, email))
}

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
