// Conference read endpoints: all, calendar, upcoming, by-id. All are anonymous;
// only the by-id read looks at who is asking.
package api

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"confnotifier/internal/store"
)

// defaultLimit / maxLimit bound one page of a conference list.
const (
	defaultLimit = 30
	maxLimit     = 100
)

// handleConferences returns every tracked conference, newest first.
func (s *Server) handleConferences(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pagination(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, err := s.queryAll(r.Context(), limit, offset)
	writeConferences(w, "conferences", rows, err)
}

// handleCalendar returns conferences with a submission deadline inside month.
func (s *Server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	start, end, err := monthRange(r.URL.Query().Get("month"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid month, use YYYY-MM")
		return
	}
	rows, err := s.queryCalendar(r.Context(), start, end)
	writeConferences(w, "calendar", rows, err)
}

// handleUpcoming returns conferences with at least one open submission deadline.
func (s *Server) handleUpcoming(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pagination(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, err := s.queryUpcoming(r.Context(), limit, offset)
	writeConferences(w, "upcoming", rows, err)
}

// writeConferences answers a public list read.
func writeConferences(w http.ResponseWriter, what string, rows []conferenceRow, err error) {
	if err != nil {
		writeDBError(w, what, err)
		return
	}
	writeJSON(w, http.StatusOK, conferenceListJSON(rows, nil))
}

// handleConference returns one conference by id, with this user's bookmark state
// when signed in.
func (s *Server) handleConference(w http.ResponseWriter, r *http.Request) {
	id, apiErr := conferenceID(r)
	if apiErr != nil {
		writeError(w, apiErr.status, apiErr.detail)
		return
	}
	if id == updatePage {
		writeJSON(w, http.StatusOK, updatePageJSON())
		return
	}
	row, err := s.queryConference(r.Context(), id)
	if err != nil {
		writeDBError(w, "conference", err)
		return
	}
	if row == nil {
		writeError(w, http.StatusNotFound, errNoConference.detail)
		return
	}
	out := conferenceJSON(*row, nowDate())
	if userID := s.optionalAuth(r); userID != "" {
		marked, err := store.IsBookmarked(r.Context(), s.pool, userID, id)
		if err != nil {
			writeDBError(w, "conference bookmark", err)
			return
		}
		out["bookmarked"] = marked
	}
	writeJSON(w, http.StatusOK, out)
}

// errNoConference is a conference id that is well-formed but unknown.
var errNoConference = &apiError{http.StatusNotFound, "Conference not found"}

// conferenceID reads the conf_id path value. A number too large for the database
// is simply an id nobody has.
func conferenceID(r *http.Request) (int, *apiError) {
	raw := r.PathValue("conf_id")
	if _, err := strconv.Atoi(raw); err != nil {
		return 0, &apiError{http.StatusBadRequest, "Invalid conference id"}
	}
	id, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, errNoConference
	}
	return int(id), nil
}

// pagination reads limit and offset. A value out of range is an error, not a
// silent default: the caller would otherwise misread which page it got.
func pagination(q url.Values) (limit, offset int, err error) {
	limit = defaultLimit
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxLimit {
			return 0, 0, fmt.Errorf("limit must be a number from 1 to %d", maxLimit)
		}
	}
	if v := q.Get("offset"); v != "" {
		if offset, err = strconv.Atoi(v); err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("offset must be 0 or more")
		}
	}
	return limit, offset, nil
}
