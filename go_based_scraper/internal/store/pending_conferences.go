// Conferences saved but never announced (Python notifier/pending_query.py).
package store

import (
	"context"
	"fmt"
	"strings"
)

// PendingDeadline is one deadline on a pending conference.
type PendingDeadline struct {
	Type  string
	Date  string
	Label string
}

// UnnotifiedConference is a saved conference whose announcement never went out.
type UnnotifiedConference struct {
	ID          int
	Title       string
	DateStart   *string
	DateEnd     *string
	City        *string
	Website     string
	Organizer   *string
	Category    *string
	Description *string
	Deadlines   []PendingDeadline
}

// LoadUnnotifiedConferences returns conferences still flagged is_notified =
// FALSE with a submission deadline inside the announce window, oldest first.
// These are the rows a later run retries after a failed Telegram post.
func LoadUnnotifiedConferences(ctx context.Context, p *Pool, windowDays int) ([]UnnotifiedConference, error) {
	rows, err := p.Query(ctx, unnotifiedQuery(windowDays))
	if err != nil {
		return nil, fmt.Errorf("load unnotified conferences: %w", err)
	}
	defer rows.Close()

	dates := make([]*string, len(DeadlineTypes))
	labels := make([]*string, len(DeadlineTypes))
	var out []UnnotifiedConference
	for rows.Next() {
		var c UnnotifiedConference
		dst := []any{&c.ID, &c.Title, &c.DateStart, &c.DateEnd, &c.City,
			&c.Website, &c.Organizer, &c.Category, &c.Description}
		for i := range DeadlineTypes {
			dates[i], labels[i] = nil, nil
			dst = append(dst, &dates[i], &labels[i])
		}
		if err := rows.Scan(dst...); err != nil {
			return nil, fmt.Errorf("scan unnotified conference: %w", err)
		}
		for i, typ := range DeadlineTypes {
			if dates[i] == nil {
				continue
			}
			c.Deadlines = append(c.Deadlines, PendingDeadline{
				Type: typ, Date: *dates[i], Label: deref(labels[i]),
			})
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// unnotifiedQuery builds the pending announcement query. Dates are cast to text
// so they scan straight into strings, and only the named deadline columns are
// consulted (the wide pair is what the notifier renders).
func unnotifiedQuery(windowDays int) string {
	cols := make([]string, 0, 2*len(DeadlineTypes))
	window := make([]string, 0, len(DeadlineTypes))
	for _, typ := range DeadlineTypes {
		cols = append(cols, typ+"_deadline::text", typ+"_deadline_label")
		window = append(window, fmt.Sprintf(
			"(%[1]s_deadline IS NOT NULL AND %[1]s_deadline >= CURRENT_DATE "+
				"AND %[1]s_deadline <= CURRENT_DATE + INTERVAL '%[2]d days')", typ, windowDays))
	}
	return "SELECT id, title, date_start::text, date_end::text, city, website, " +
		"organizer, category, description, " + strings.Join(cols, ", ") +
		" FROM conferences WHERE is_notified = FALSE" +
		" AND (date_start IS NULL OR date_start >= CURRENT_DATE)" +
		" AND (" + strings.Join(window, " OR ") + ")" +
		" ORDER BY created_at ASC"
}

// deref renders an optional text column as a plain string.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
