package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// identity is who a verified provider token says the caller is.
type identity struct {
	column string // the users column that holds the provider's id
	id     string
	email  string
	// ownsEmail: the provider vouches that the caller owns the address now, so an
	// existing account with that address is theirs.
	ownsEmail bool
	// validAfter is when the provider last ended the caller's sessions, as a
	// password reset does; zero when unknown.
	validAfter time.Time
}

// account is one users row.
type account struct {
	id           string
	username     string
	email        string
	tokenVersion int
	createdAt    time.Time
	deletedAt    *time.Time
	lastLoginAt  *time.Time
}

const accountColumns = "id::text, username, email, token_version, created_at, deleted_at, last_login_at"

func (a *account) scanTargets() []any {
	return []any{&a.id, &a.username, &a.email, &a.tokenVersion, &a.createdAt, &a.deletedAt, &a.lastLoginAt}
}

// json is the UserOut contract, shared by /auth/login and /me.
func (a *account) json() map[string]any {
	return map[string]any{
		"id":         a.id,
		"username":   a.username,
		"email":      a.email,
		"created_at": a.createdAt.UTC().Format(time.RFC3339),
	}
}

// maxSignUpTries bounds retries when a generated username is taken or the same
// person signs up twice at once.
const maxSignUpTries = 10

var errEmailTaken = &apiError{http.StatusConflict, "Email already in use with another provider — use original sign-in method"}

// signIn finds or creates the account for a verified identity and answers with a
// JWT. Shared by both providers so the grace period, login metadata and username
// retries live in exactly one place.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request, who identity, body loginIn) {
	var acc *account
	var err error
	for range maxSignUpTries {
		// One transaction per try: the account, its reactivation and the login
		// record are saved together or not at all.
		err = s.pool.InTx(r.Context(), func(tx pgx.Tx) error {
			acc, err = findOrCreateAccount(r.Context(), tx, who)
			if err != nil {
				return err
			}
			return recordLogin(r, tx, acc, who, body)
		})
		if !isUniqueViolation(err) {
			break
		}
	}
	var refused *apiError
	if errors.As(err, &refused) {
		writeError(w, refused.status, refused.detail)
		return
	}
	if err != nil {
		writeDBError(w, "sign in", err)
		return
	}
	token, err := s.jwt.create(acc.id, acc.email, acc.tokenVersion)
	if err != nil {
		log.Printf("sign token: %v", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": acc.json()})
}

// findOrCreateAccount returns the caller's account, locked until the transaction
// ends: the one of this provider id, else the one with this email address, else a
// new one. A deleted account is refused during its grace period.
func findOrCreateAccount(ctx context.Context, tx pgx.Tx, who identity) (*account, error) {
	acc, err := selectAccount(ctx, tx, who.column+" = $1", who.id)
	if isNotFound(err) {
		acc, err = selectAccount(ctx, tx, "lower(email) = lower($1)", who.email)
		if isNotFound(err) {
			acc = &account{}
			err = tx.QueryRow(ctx, "INSERT INTO users ("+who.column+", email, username) VALUES ($1, $2, $3) RETURNING "+accountColumns,
				who.id, who.email, generateUsernameCandidate()).Scan(acc.scanTargets()...)
			return acc, err
		}
		if err == nil && !who.ownsEmail {
			return nil, errEmailTaken
		}
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE users SET "+who.column+" = $1 WHERE id = $2", who.id, acc.id)
		}
	}
	if err != nil {
		return nil, err
	}
	if acc.deletedAt != nil {
		if left := time.Until(acc.deletedAt.AddDate(0, 0, gracePeriodDays)); left > 0 {
			return nil, &apiError{http.StatusForbidden, fmt.Sprintf(
				"Account was deleted %d day(s) ago. Contact admin to restore, or try again in %d day(s).",
				int(time.Since(*acc.deletedAt).Hours()/24), int(math.Ceil(left.Hours()/24)))}
		}
	}
	return acc, nil
}

func selectAccount(ctx context.Context, tx pgx.Tx, where, arg string) (*account, error) {
	var a account
	err := tx.QueryRow(ctx, "SELECT "+accountColumns+" FROM users WHERE "+where+" LIMIT 1 FOR UPDATE", arg).
		Scan(a.scanTargets()...)
	return &a, err
}

// recordLogin stores the login on the user and in login_events, and reopens an
// account whose grace period is over. The first sign-in after a password reset
// also ends every older session: whoever knew the old password is out.
func recordLogin(r *http.Request, tx pgx.Tx, acc *account, who identity, body loginIn) error {
	ip, agent := optStr(clientIP(r)), optStr(r.UserAgent())
	phone, device := optStr(body.PhoneModel), optStr(body.DeviceInfo)
	endSessions := acc.lastLoginAt != nil && who.validAfter.After(*acc.lastLoginAt)
	err := tx.QueryRow(r.Context(),
		"UPDATE users SET deleted_at = NULL, last_login_at = now(), last_login_ip = $1, ip_address = $1, "+
			"phone_model = COALESCE($2, phone_model), user_agent = $3, "+
			"device_info = COALESCE($4, device_info), "+
			"token_version = token_version + CASE WHEN $6 THEN 1 ELSE 0 END WHERE id = $5 RETURNING token_version",
		ip, phone, agent, device, acc.id, endSessions).Scan(&acc.tokenVersion)
	if err != nil {
		return fmt.Errorf("record login: %w", err)
	}
	if endSessions {
		if _, err := tx.Exec(r.Context(), "DELETE FROM device_tokens WHERE user_id = $1", acc.id); err != nil {
			return fmt.Errorf("end old sessions: %w", err)
		}
	}
	if _, err := tx.Exec(r.Context(),
		"INSERT INTO login_events (user_id, ip_address, user_agent, phone_model, device_info) "+
			"VALUES ($1, $2, $3, $4, $5)", acc.id, ip, agent, phone, device); err != nil {
		return fmt.Errorf("record login event: %w", err)
	}
	return nil
}
