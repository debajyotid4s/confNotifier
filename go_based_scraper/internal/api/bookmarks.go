// Bookmark endpoints: list, add, remove. All require authentication.
package api

import (
	"net/http"

	"confnotifier/internal/store"
)

// handleListBookmarks returns the caller's bookmarked conferences, soonest
// deadline first.
func (s *Server) handleListBookmarks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.queryBookmarked(r.Context(), payloadFrom(r).Sub)
	if err != nil {
		writeDBError(w, "list bookmarks", err)
		return
	}
	writeJSON(w, http.StatusOK, conferenceListJSON(rows, true))
}

// handleAddBookmark bookmarks a conference (idempotent).
func (s *Server) handleAddBookmark(w http.ResponseWriter, r *http.Request) {
	id, apiErr := conferenceID(r)
	if apiErr != nil {
		writeError(w, apiErr.status, apiErr.detail)
		return
	}
	err := store.AddBookmark(r.Context(), s.pool, payloadFrom(r).Sub, id)
	switch {
	case isForeignKeyViolation(err):
		writeError(w, http.StatusNotFound, errNoConference.detail)
	case err != nil:
		writeDBError(w, "add bookmark", err)
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
	}
}

// handleRemoveBookmark removes a bookmark (idempotent).
func (s *Server) handleRemoveBookmark(w http.ResponseWriter, r *http.Request) {
	id, apiErr := conferenceID(r)
	if apiErr != nil && apiErr != errNoConference {
		writeError(w, apiErr.status, apiErr.detail)
		return
	}
	if err := store.DeleteBookmark(r.Context(), s.pool, payloadFrom(r).Sub, id); err != nil {
		writeDBError(w, "remove bookmark", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
