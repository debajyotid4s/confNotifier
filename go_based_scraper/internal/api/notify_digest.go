// The daily push to every app: the Telegram digest, in the form of a notification.
package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"confnotifier/internal/store"
)

const (
	digestDays = store.ReminderWindowDays
	// digestLines is how many deadlines a notification has room for.
	digestLines = 5
)

// digestLine is one submission deadline that is still open.
type digestLine struct {
	Title    string
	Type     string
	Day      time.Time
	Previous *time.Time
	DaysLeft int
}

const digestSQL = `
	SELECT COALESCE(c.title, ''), dl.type, dl.day, dl.previous, dl.day - CURRENT_DATE
	  FROM conferences c` + deadlineJoins + `
	 CROSS JOIN LATERAL (VALUES
	       ('abstract', ` + abstractDeadline + `, COALESCE(cd_abs.deadline_previous, c.abstract_deadline_previous)),
	       ('full paper', ` + fullPaperDeadline + `, COALESCE(cd_full.deadline_previous, c.full_paper_deadline_previous))
	       ) AS dl(type, day, previous)
	 WHERE dl.day >= CURRENT_DATE
	 ORDER BY dl.day, c.id, dl.type
`

// dailyDigest is today's push. The title is empty when no deadline is open.
func dailyDigest(ctx context.Context, db store.DB) (title, body string, err error) {
	rows, err := db.Query(ctx, digestSQL)
	if err != nil {
		return "", "", err
	}
	open, err := pgx.CollectRows(rows, pgx.RowToStructByPos[digestLine])
	if err != nil {
		return "", "", err
	}
	title, body = digestFor(open)
	return title, body, nil
}

// digestFor lists the deadlines of the next 30 days, soonest first, or the next few
// after that when there are none.
func digestFor(open []digestLine) (title, body string) {
	soon := 0
	for _, l := range open {
		if l.DaysLeft <= digestDays {
			soon++
		}
	}
	day := "2 Jan"
	switch soon {
	case 0:
		if len(open) == 0 {
			return "", ""
		}
		title, day = "The next deadlines", "2 Jan 2006"
		open = open[:min(len(open), 3)]
	case 1:
		title, open = fmt.Sprintf("1 deadline in the next %d days", digestDays), open[:1]
	default:
		title, open = fmt.Sprintf("%d deadlines in the next %d days", soon, digestDays), open[:soon]
	}
	var lines []string
	for _, l := range open[:min(len(open), digestLines)] {
		line := fmt.Sprintf("%s: %s, %s", l.Day.Format(day), shortTitle(l.Title, 40), l.Type)
		if l.Previous != nil && !l.Previous.Equal(l.Day) {
			line += ", was " + l.Previous.Format(day)
		}
		lines = append(lines, line)
	}
	if more := len(open) - digestLines; more > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", more))
	}
	return title, strings.Join(lines, "\n")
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
