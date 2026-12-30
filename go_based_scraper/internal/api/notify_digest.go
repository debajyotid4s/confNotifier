// Digest copy: upcoming-deadline sampling and the morning/evening message.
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
	if i := strings.IndexAny(title, ",("); i >= 0 {
		title = title[:i]
	}
	title = strings.TrimSpace(title)
	// By character: cutting a multi-byte one in half is text Postgres rejects.
	if r := []rune(title); len(r) > width {
		return string(r[:width])
	}
	return title
}

// upcomingSample returns up to `limit` conference titles with their next open
// submission deadline within `days`, soonest first.
func upcomingSample(ctx context.Context, p *store.Pool, days, limit int) ([]deadlineSample, error) {
	rows, err := p.Query(ctx,
		"SELECT COALESCE(c.title, ''), "+openDeadline+" FROM conferences c"+deadlineJoins+
			"WHERE "+openDeadline+" BETWEEN CURRENT_DATE AND CURRENT_DATE + $1::int"+
			byOpenDeadline+" LIMIT $2", days, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[deadlineSample])
}

// digestBody builds notification copy from real upcoming deadlines. When they
// cannot be read the generic copy still goes out.
func digestBody(ctx context.Context, p *store.Pool, timeOfDay string) string {
	greeting := "Evening check-in"
	if timeOfDay == "morning" {
		greeting = "Good morning"
	}
	rows, err := upcomingSample(ctx, p, 7, 3)
	if err != nil {
		logDBError("digest copy", err)
	}
	return digestBodyFor(rows, timeOfDay, greeting)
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
