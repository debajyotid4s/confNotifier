package api

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// conferenceRow is one projected conference: the wide columns plus the two
// submission deadlines resolved from the child table (falling back to the wide
// columns when the child table is missing).
type conferenceRow struct {
	id                int
	title             string
	dateStart         string
	dateEnd           string
	website           string
	city              string
	organizer         string
	category          string
	description       string
	abstractDeadline  string
	fullPaperDeadline string
}

// confSelect is the canonical projection: one LEFT JOIN per submission deadline
// type resolves each deadline from the child table, falling back to the wide
// column so callers never need a follow-up query.
const confSelect = `
	SELECT c.id, c.title, c.date_start, c.date_end, c.website, c.city,
	       c.organizer, c.category, c.description,
	       COALESCE(cd_abs.deadline, c.abstract_deadline) AS abstract_deadline,
	       COALESCE(cd_full.deadline, c.full_paper_deadline) AS full_paper_deadline
	FROM conferences c
	LEFT JOIN conference_deadlines cd_abs
	       ON cd_abs.conference_id = c.id AND cd_abs.type = 'abstract'
	LEFT JOIN conference_deadlines cd_full
	       ON cd_full.conference_id = c.id AND cd_full.type = 'full_paper'
`

// soonestDeadline is the ORDER BY key: the nearest submission deadline, with
// NULLs sorted last via the 9999 sentinel.
const soonestDeadline = `
	LEAST(
		COALESCE(cd_abs.deadline, c.abstract_deadline, DATE '9999-12-31'),
		COALESCE(cd_full.deadline, c.full_paper_deadline, DATE '9999-12-31')
	)
`

// hasOpenDeadline is true when any submission deadline is today or later.
const hasOpenDeadline = `
	(COALESCE(cd_abs.deadline, c.abstract_deadline) >= CURRENT_DATE
	 OR COALESCE(cd_full.deadline, c.full_paper_deadline) >= CURRENT_DATE)
`

// wideWhere* are the WHERE clauses used by the wide-column fallback (when the
// conference_deadlines child table is absent). They mirror the child-table
// filters so a not-yet-migrated database returns the same rows, not every
// conference.
const (
	wideWhereCalendar = `
		(c.abstract_deadline >= $1 AND c.abstract_deadline < $2)
		 OR (c.full_paper_deadline >= $1 AND c.full_paper_deadline < $2)
	`
	wideWhereUpcoming = `
		c.abstract_deadline >= CURRENT_DATE
		 OR c.full_paper_deadline >= CURRENT_DATE
	`
	wideWhereByID = "c.id = $1"
)

// maxCalendarRows bounds a calendar month's results.
const maxCalendarRows = 500

// defaultLimit / maxLimit bound the upcoming list.
const (
	defaultLimit = 30
	maxLimit     = 100
)

// queryCalendar fetches conferences with a deadline in [start, end).
func (s *Server) queryCalendar(ctx context.Context, start, end string) []conferenceRow {
	rows, err := s.pool.Query(ctx, confSelect+
		" WHERE (COALESCE(cd_abs.deadline, c.abstract_deadline) >= $1 "+
		"AND COALESCE(cd_abs.deadline, c.abstract_deadline) < $2) "+
		"OR (COALESCE(cd_full.deadline, c.full_paper_deadline) >= $1 "+
		"AND COALESCE(cd_full.deadline, c.full_paper_deadline) < $2) "+
		"ORDER BY "+soonestDeadline+" ASC, c.id ASC LIMIT "+strconv.Itoa(maxCalendarRows),
		start, end)
	return s.scanConferences(ctx, rows, err, wideWhereCalendar, start, end)
}

// queryUpcoming fetches conferences with an open submission deadline.
func (s *Server) queryUpcoming(ctx context.Context, limit, offset int) []conferenceRow {
	rows, err := s.pool.Query(ctx, confSelect+
		" WHERE "+hasOpenDeadline+" "+
		"ORDER BY "+soonestDeadline+" ASC, c.id ASC LIMIT $1 OFFSET $2",
		limit, offset)
	return s.scanConferences(ctx, rows, err, wideWhereUpcoming)
}

// queryConference fetches a single conference by id.
func (s *Server) queryConference(ctx context.Context, id int) *conferenceRow {
	rows, err := s.pool.Query(ctx, confSelect+" WHERE c.id = $1", id)
	confs := s.scanConferences(ctx, rows, err, wideWhereByID, id)
	if len(confs) == 0 {
		return nil
	}
	return &confs[0]
}

// scanConferences reads rows, falling back to wide columns when the child table
// is missing, and returns the projected rows. The where fragment (with args) is
// reused for the fallback so a not-yet-migrated database returns the same rows.
func (s *Server) scanConferences(ctx context.Context, rows pgx.Rows, err error, where string, args ...any) []conferenceRow {
	if err != nil {
		if isUndefined(err) {
			return s.scanConferencesWide(ctx, where, args...)
		}
		return nil
	}
	defer rows.Close()
	var out []conferenceRow
	for rows.Next() {
		var c conferenceRow
		if err := rows.Scan(&c.id, &c.title, &c.dateStart, &c.dateEnd, &c.website,
			&c.city, &c.organizer, &c.category, &c.description,
			&c.abstractDeadline, &c.fullPaperDeadline); err != nil {
			return nil
		}
		out = append(out, c)
	}
	return out
}

// scanConferencesWide re-queries without the child table when it is missing,
// applying the same WHERE filter the primary query used.
func (s *Server) scanConferencesWide(ctx context.Context, where string, args ...any) []conferenceRow {
	q := "SELECT c.id, c.title, c.date_start, c.date_end, c.website, c.city, " +
		"c.organizer, c.category, c.description, c.abstract_deadline, c.full_paper_deadline " +
		"FROM conferences c"
	if where != "" {
		q += " WHERE " + where
	}
	rows, ferr := s.pool.Query(ctx, q, args...)
	if ferr != nil {
		return nil
	}
	defer rows.Close()
	var out []conferenceRow
	for rows.Next() {
		var c conferenceRow
		if e := rows.Scan(&c.id, &c.title, &c.dateStart, &c.dateEnd, &c.website,
			&c.city, &c.organizer, &c.category, &c.description,
			&c.abstractDeadline, &c.fullPaperDeadline); e != nil {
			return nil
		}
		out = append(out, c)
	}
	return out
}
