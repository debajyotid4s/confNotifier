package api

import (
	"confnotifier/internal/store"
	"net/http"
)

// loginIn is the POST /auth/login body.
type loginIn struct {
	Provider   string `json:"provider"`
	IDToken    string `json:"id_token"`
	PhoneModel string `json:"phone_model"`
	DeviceInfo string `json:"device_info"`
}

// authRateLimit / authRateWindow throttle sign-in attempts per provider per IP.
const (
	authRateLimit  = 10
	authRateWindow = 60
)

// GRACE_PERIOD_DAYS is how long a soft-deleted account stays restorable.
const gracePeriodDays = 7

// handleLogin verifies a provider token, find-or-creates the user, and issues a
// JWT. Shared by both providers so the grace period, login metadata and
// username-collision retries live in exactly one place.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body loginIn
	if err := jsonBody(r, &body); err != nil || body.Provider == "" || body.IDToken == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"detail": "provider and id_token required"})
		return
	}
	if body.Provider != "google" && body.Provider != "firebase" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"detail": "provider must be 'google' or 'firebase'"})
		return
	}
	if !s.limiter.allowed("rl:auth:" + body.Provider + ":" + clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"detail": "Too many login attempts — try again later"})
		return
	}

	ip := clientIP(r)
	if ip == "unknown" {
		ip = ""
	}
	ua := r.Header.Get("User-Agent")
	ctx := r.Context()

	switch body.Provider {
	case "google":
		sub, email, err := s.verifyGoogle(ctx, body.IDToken)
		if err != nil {
			writeJSON(w, err.Status(), map[string]any{"detail": err.detail})
			return
		}
		s.upsertUser(ctx, w, "google_subject_id", sub, email, body, ip, ua)
	case "firebase":
		uid, email, verified, err := verifyFirebaseIDToken(ctx, body.IDToken)
		if err != nil {
			writeJSON(w, err.Status(), map[string]any{"detail": err.detail})
			return
		}
		if uid == "" || email == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"detail": "Firebase token missing uid/email"})
			return
		}
		if !verified {
			writeJSON(w, http.StatusForbidden, map[string]any{"detail": "Email not verified — check your inbox"})
			return
		}
		s.upsertUser(ctx, w, "firebase_uid", uid, email, body, ip, ua)
	}
}

// handleLogout revokes the caller's tokens by bumping their token version.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	uid := payloadFrom(r).Sub
	if _, err := store.BumpTokenVersion(r.Context(), s.pool, uid); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"detail": "Logout failed — try again"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
