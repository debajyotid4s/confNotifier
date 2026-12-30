// User endpoints: GET and DELETE /me.
package api

import (
	"net/http"

	"confnotifier/internal/store"
)

// handleMe returns the caller's profile.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	var a account
	err := s.pool.QueryRow(r.Context(),
		"SELECT "+accountColumns+" FROM users WHERE id = $1",
		payloadFrom(r).Sub).Scan(a.scanTargets()...)
	if isNotFound(err) {
		writeError(w, http.StatusNotFound, "User not found")
		return
	}
	if err != nil {
		writeDBError(w, "me", err)
		return
	}
	writeJSON(w, http.StatusOK, a.json())
}

// handleDeleteMe deletes the caller for good: the sign-in at Firebase, then everything
// stored here. Firebase comes first: if the database then fails, the app's token still
// works and the request can simply be repeated.
func (s *Server) handleDeleteMe(w http.ResponseWriter, r *http.Request) {
	uid := payloadFrom(r).Sub
	var firebaseUID *string
	if err := s.pool.QueryRow(r.Context(), "SELECT firebase_uid FROM users WHERE id = $1", uid).Scan(&firebaseUID); err != nil {
		writeDBError(w, "delete account", err)
		return
	}
	if firebaseUID != nil {
		if e := s.deleteFirebaseUser(r.Context(), *firebaseUID); e != nil {
			writeError(w, e.status, e.detail)
			return
		}
	}
	if err := store.DeleteAccount(r.Context(), s.pool, uid); err != nil {
		writeDBError(w, "delete account", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
