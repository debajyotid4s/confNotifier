package api

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// conferenceRow is one conference as the API shows it. Dates are YYYY-MM-DD and
// "" means the database has no value.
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
	// The dates first announced, when the deadline has moved since.
	abstractPrevious  string
	fullPaperPrevious string
}

// The two submission deadlines: the conference_deadlines row the scraper keeps
// in step, else the conference's own column.
const (
	abstractDeadline  = "COALESCE(cd_abs.deadline, c.abstract_deadline)"
	fullPaperDeadline = "COALESCE(cd_full.deadline, c.full_paper_deadline)"
)

// conferenceSelect reads a conferenceRow. Every column but the id may be NULL,
// and dates are formatted here because pgx cannot read either into a string.
const conferenceSelect = `
	SELECT c.id, COALESCE(c.title, ''),
	       COALESCE(to_char(c.date_start, 'YYYY-MM-DD'), ''),
	       COALESCE(to_char(c.date_end, 'YYYY-MM-DD'), ''),
	       COALESCE(c.website, ''), COALESCE(c.city, ''), COALESCE(c.organizer, ''),
	       COALESCE(c.category, ''), COALESCE(c.description, ''),
	       COALESCE(to_char(` + abstractDeadline + `, 'YYYY-MM-DD'), ''),
	       COALESCE(to_char(` + fullPaperDeadline + `, 'YYYY-MM-DD'), ''),
	       COALESCE(to_char(NULLIF(COALESCE(cd_abs.deadline_previous, c.abstract_deadline_previous), ` + abstractDeadline + `), 'YYYY-MM-DD'), ''),
	       COALESCE(to_char(NULLIF(COALESCE(cd_full.deadline_previous, c.full_paper_deadline_previous), ` + fullPaperDeadline + `), 'YYYY-MM-DD'), '')
	FROM conferences c` + deadlineJoins

const deadlineJoins = `
	LEFT JOIN conference_deadlines cd_abs
	       ON cd_abs.conference_id = c.id AND cd_abs.type = 'abstract'
	LEFT JOIN conference_deadlines cd_full
	       ON cd_full.conference_id = c.id AND cd_full.type = 'full_paper'
`

// openDeadline is the next submission still open (LEAST skips a NULL), else NULL. An
// abstract deadline that has passed does not hide an open full paper deadline.
const openDeadline = "LEAST(CASE WHEN " + abstractDeadline + " >= CURRENT_DATE THEN " + abstractDeadline + " END, " +
	"CASE WHEN " + fullPaperDeadline + " >= CURRENT_DATE THEN " + fullPaperDeadline + " END)"

// byOpenDeadline puts what closes next first, then what closed last, then the
// conferences without a deadline.
const byOpenDeadline = " ORDER BY " + openDeadline + " NULLS LAST, " +
	"GREATEST(" + abstractDeadline + ", " + fullPaperDeadline + ") DESC NULLS LAST, c.id"

// queryAll fetches every tracked conference, newest first.
func (s *Server) queryAll(ctx context.Context, limit, offset int) ([]conferenceRow, error) {
	return s.queryConferences(ctx, "ORDER BY c.id DESC LIMIT $1 OFFSET $2", limit, offset)
}

// queryCalendar fetches conferences with a deadline in [start, end), at most 500.
func (s *Server) queryCalendar(ctx context.Context, start, end string) ([]conferenceRow, error) {
	return s.queryConferences(ctx,
		"WHERE ("+abstractDeadline+" >= $1 AND "+abstractDeadline+" < $2) "+
			"OR ("+fullPaperDeadline+" >= $1 AND "+fullPaperDeadline+" < $2)"+
			" ORDER BY LEAST("+abstractDeadline+", "+fullPaperDeadline+"), c.id LIMIT 500",
		start, end)
}

// queryUpcoming fetches conferences with an open submission deadline.
func (s *Server) queryUpcoming(ctx context.Context, limit, offset int) ([]conferenceRow, error) {
	return s.queryConferences(ctx,
		"WHERE "+openDeadline+" IS NOT NULL"+byOpenDeadline+" LIMIT $1 OFFSET $2",
		limit, offset)
}

// queryBookmarked fetches the user's bookmarked conferences.
func (s *Server) queryBookmarked(ctx context.Context, userID string) ([]conferenceRow, error) {
	return s.queryConferences(ctx,
		"JOIN bookmarks b ON b.conference_id = c.id WHERE b.user_id = $1"+byOpenDeadline, userID)
}

// queryConference fetches one conference by id, or nil when there is none.
func (s *Server) queryConference(ctx context.Context, id int) (*conferenceRow, error) {
	rows, err := s.queryConferences(ctx, "WHERE c.id = $1", id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// queryConferences runs conferenceSelect with the given clauses.
func (s *Server) queryConferences(ctx context.Context, clauses string, args ...any) ([]conferenceRow, error) {
	rows, err := s.pool.Query(ctx, conferenceSelect+clauses, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (conferenceRow, error) {
		var c conferenceRow
		err := row.Scan(&c.id, &c.title, &c.dateStart, &c.dateEnd, &c.website,
			&c.city, &c.organizer, &c.category, &c.description,
			&c.abstractDeadline, &c.fullPaperDeadline, &c.abstractPrevious, &c.fullPaperPrevious)
		return c, err
	})
}
