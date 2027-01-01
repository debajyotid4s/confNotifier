// The number every conference gets, once and for ever.
package store

import (
	"context"
	"fmt"
	"time"

	"confnotifier/internal/conf"
)

// FirstConferenceNumber is the number of the first conference. Numbers are the
// conferences' ids and have six digits.
const FirstConferenceNumber = 321123

// takeConferenceNumber returns the next number. The counter stays locked until the
// transaction ends: two saves never get the same number, and a save that fails
// gives its number back, so there are no gaps. A number is not used again, not even
// after its conference was deleted.
func takeConferenceNumber(ctx context.Context, tx DB) (int, error) {
	var number int
	err := tx.QueryRow(ctx, "UPDATE conference_counter SET next_number = next_number + 1 "+
		"RETURNING next_number - 1").Scan(&number)
	if err != nil {
		return 0, fmt.Errorf("take a conference number: %w", err)
	}
	return number, nil
}

// conferenceCode is the code of an extracted conference with this number.
func conferenceCode(c map[string]any, number int) string {
	var deadlines []time.Time
	for _, typ := range DeadlineTypes {
		if d := conf.CoerceDate(extractDeadlineDate(c[typ+"_deadline"])); !d.IsZero() {
			deadlines = append(deadlines, d)
		}
	}
	return conf.ConferenceCode(confStr(c, "title"), confStr(c, "website"), conf.CoerceDate(c["date_start"]), deadlines, number)
}
