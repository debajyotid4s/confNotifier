// Digest copy: upcoming-deadline sampling and the morning/evening message
// builders. Split out of notify.go so each file stays small.
package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"confnotifier/internal/store"
)

// deadlineSample is one (title, nearest deadline) row for digest copy.
type deadlineSample struct {
	Title    string
	Deadline time.Time
}

// shortTitle truncates a title for notification copy, cutting at a comma or
// parenthesis and a fixed width.
func shortTitle(title string, width int) string {
	s := title
	for _, cut := range []string{",", "("} {
		if i := strings.Index(s, cut); i >= 0 {
			s = s[:i]
		}
	}
	s = strings.TrimSpace(s)
	if len(s) > width {
		return s[:width]
	}
	return s
}

// upcomingSample returns up to `limit` conference titles with their nearest
// submission deadline within `days`, soonest first. It falls back to the wide
// deadline columns when the conference_deadlines child table is missing.
func upcomingSample(ctx context.Context, p *store.Pool, days, limit int) []deadlineSample {
	rows, err := p.Query(ctx, childDeadlineQuery, days, limit)
	if err != nil {
		if isUndefined(err) {
			return sampleRows(ctx, p, wideDeadlineQuery, days, limit)
		}
		return nil
	}
	return collectSamples(rows)
}

// collectSamples reads deadline-sampling rows into samples. On a scan error it
// returns nil (non-fatal for digest copy).
func collectSamples(rows pgx.Rows) []deadlineSample {
	defer rows.Close()
	var out []deadlineSample
	for rows.Next() {
		var r deadlineSample
		if err := rows.Scan(&r.Title, &r.Deadline); err != nil {
			return nil
		}
		out = append(out, r)
	}
	return out
}

// childDeadlineQuery samples deadlines from the child table, falling back to
// wide columns when that table has not been migrated yet.
const childDeadlineQuery = `
		SELECT c.title, LEAST(
			COALESCE(cd_abs.deadline,  c.abstract_deadline,  DATE '9999-12-31'),
			COALESCE(cd_full.deadline, c.full_paper_deadline, DATE '9999-12-31'))
		FROM conferences c
		LEFT JOIN conference_deadlines cd_abs
			ON cd_abs.conference_id = c.id AND cd_abs.type = 'abstract'
		LEFT JOIN conference_deadlines cd_full
			ON cd_full.conference_id = c.id AND cd_full.type = 'full_paper'
		WHERE LEAST(
			COALESCE(cd_abs.deadline,  c.abstract_deadline,  DATE '9999-12-31'),
			COALESCE(cd_full.deadline, c.full_paper_deadline, DATE '9999-12-31'))
			BETWEEN CURRENT_DATE AND CURRENT_DATE + $1::interval
		ORDER BY 2 ASC LIMIT $2`

// wideDeadlineQuery is the wide-column fallback when the child table is absent.
const wideDeadlineQuery = `
		SELECT c.title, LEAST(
			COALESCE(c.abstract_deadline,  DATE '9999-12-31'),
			COALESCE(c.full_paper_deadline, DATE '9999-12-31'))
		FROM conferences c
		WHERE LEAST(
			COALESCE(c.abstract_deadline,  DATE '9999-12-31'),
			COALESCE(c.full_paper_deadline, DATE '9999-12-31'))
			BETWEEN CURRENT_DATE AND CURRENT_DATE + $1::interval
		ORDER BY 2 ASC LIMIT $2`

// sampleRows runs a deadline-sampling query and collects (title, deadline).
func sampleRows(ctx context.Context, p *store.Pool, q string, params ...any) []deadlineSample {
	rows, err := p.Query(ctx, q, params...)
	if err != nil {
		return nil
	}
	return collectSamples(rows)
}

// digestBody builds notification copy from real upcoming deadlines.
func digestBody(ctx context.Context, p *store.Pool, timeOfDay string) string {
	greeting := "Evening check-in"
	if timeOfDay == "morning" {
		greeting = "Good morning"
	}
	return digestBodyFor(upcomingSample(ctx, p, 7, 3), timeOfDay, greeting)
}

// digestBodyFor builds copy from already-fetched samples.
func digestBodyFor(rows []deadlineSample, timeOfDay, greeting string) string {
	if len(rows) == 0 {
		if timeOfDay == "morning" {
			return greeting + " — check today's CFP deadlines"
		}
		return greeting + " — anything closing soon?"
	}
	first := rows[0]
	when := first.Deadline.Format("Jan 02")
	count := len(rows)
	if timeOfDay == "morning" {
		return fmt.Sprintf("%s — %s deadline %s — %d this week", greeting, shortTitle(first.Title, 30), when, count)
	}
	return fmt.Sprintf("%s — %d deadline(s) within 7 days, don't miss out", greeting, count)
}
