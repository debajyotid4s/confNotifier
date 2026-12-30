package api

import (
	"net/http"

	"confnotifier/internal/store"
)

// loginIn is the POST /auth/login body.
type loginIn struct {
	Provider   string `json:"provider"`
	IDToken    string `json:"id_token"`
	PhoneModel string `json:"phone_model"`
	DeviceInfo string `json:"device_info"`
}

// gracePeriodDays is how long a soft-deleted account stays closed to sign-ins.
const gracePeriodDays = 7

// handleLogin verifies a provider token, finds or creates the user, and issues a
// JWT.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body loginIn
	if err := jsonBody(r, &body); err != nil || body.Provider == "" || body.IDToken == "" {
		writeError(w, http.StatusBadRequest, "provider and id_token required")
		return
	}
	verify := map[string]func(*http.Request, string) (identity, *apiError){
		"google":   s.verifyGoogle,
		"firebase": s.verifyFirebase,
	}[body.Provider]
	if verify == nil {
		writeError(w, http.StatusBadRequest, "provider must be 'google' or 'firebase'")
		return
	}
	who, err := verify(r, body.IDToken)
	if err != nil {
		writeError(w, err.status, err.detail)
		return
	}
	s.signIn(w, r, who, body)
}

// handleLogout signs the caller out: every token of the account stops working, and
// the device named in the optional body {"fcm_token": "..."} gets no more pushes.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var body deviceIn
	if err := jsonBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if err := store.SignOut(r.Context(), s.pool, payloadFrom(r).Sub, body.FCMToken); err != nil {
		writeDBError(w, "logout", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
