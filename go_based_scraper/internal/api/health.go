// /health and /ping.
package api

import (
	"context"
	"log"
	"net/http"
	"time"
)

// handlePing answers without touching the database, so a service that calls it to keep
// the free instance awake lets the database sleep.
func handlePing(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleHealth reports whether the database answers. Anonymous callers get only
// {"ok": ...}; the internal secret adds which dependency failed, so a probe never
// leaks that.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	status, db := http.StatusOK, "ok"
	if err := s.pool.Ping(ctx); err != nil {
		log.Printf("health: database: %v", err)
		status, db = http.StatusServiceUnavailable, "error"
	}
	body := map[string]any{"ok": status == http.StatusOK}
	if internalAuthorized(r) {
		body["db"] = db
	}
	writeJSON(w, status, body)
}
