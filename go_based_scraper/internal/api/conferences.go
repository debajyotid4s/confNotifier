// Conference read endpoints: calendar, upcoming, by-id.
//
// All three are anonymous, cached, and rate-limited. Bookmark state is only
// resolved when a valid token is present, so anonymous responses stay shareable
// across users in the cache. Reads degrade gracefully when the
// conference_deadlines child table is absent (fallback to wide columns), so a
// not-yet-migrated database never takes down a read.
package api

import (
	"net/http"
	"strconv"
)

// handleCalendar returns conferences with a submission deadline inside month.
func (s *Server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	start, end, err := monthRange(month)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"detail": "Invalid month, use YYYY-MM"})
		return
	}
	rows := s.queryCalendar(r.Context(), start, end)
	out := s.mapConferenceRows(rows, "", true)
	writeJSON(w, http.StatusOK, out)
}

// handleUpcoming returns conferences with at least one open submission deadline.
func (s *Server) handleUpcoming(w http.ResponseWriter, r *http.Request) {
	limit, offset := limitOffset(r)
	rows := s.queryUpcoming(r.Context(), limit, offset)
	out := s.mapConferenceRows(rows, "", true)
	writeJSON(w, http.StatusOK, out)
}

// handleConference returns one conference by id, overlaying this user's
// bookmark state when signed in.
func (s *Server) handleConference(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("conf_id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"detail": "Invalid conference id"})
		return
	}
	userID := s.optionalAuth(r)
	row := s.queryConference(r.Context(), id)
	if row == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"detail": "Not found"})
		return
	}
	out := s.mapConferenceRows([]conferenceRow{*row}, userID, userID != "")
	writeJSON(w, http.StatusOK, out[0])
}

// limitedRead enforces the per-IP public-read budget on a read handler,
// reusing the server's shared limiter (the same one that gates /auth/login).
// A single client is bounded across every public read, matching the contract's
// "rate-limited per client IP". A nil limiter (a hand-built Server in tests)
// fails open, so limiting never takes down a read.
func (s *Server) limitedRead(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.limiter != nil && !s.limiter.allowed("rl:read:"+clientIP(r)) {
			s.limiter.prune()
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"detail": "Too many requests — try again later"})
			return
		}
		next.ServeHTTP(w, r)
	}
}

// limitOffset parses and bounds pagination from query params.
func limitOffset(r *http.Request) (limit, offset int) {
	limit = defaultLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n >= 1 && n <= maxLimit {
			limit = n
		}
	}
	offset = 0
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
}
