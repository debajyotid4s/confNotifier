// The saving of a conference that is not in the database yet.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// savedAt returns the id of the conference saved under this website and start date,
// or 0. The two together are unique.
func savedAt(ctx context.Context, tx DB, website, dateStart string) (int, error) {
	var id int
	err := tx.QueryRow(ctx, "SELECT id FROM conferences WHERE website = $1 "+
		"AND date_start IS NOT DISTINCT FROM $2::text::date", website, nullIfEmpty(dateStart)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("look for a saved conference: %w", err)
	}
	return id, nil
}

// insertConference saves a new conference under the next number. It returns the
// deadlines that ended up stored, for the child table.
func insertConference(ctx context.Context, tx DB, conf map[string]any) (*SaveConferenceResult, map[string]any, error) {
	number, err := takeConferenceNumber(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	dlCols, dlVals := deadlineColumns(conf)
	cols := append(append([]string{"id", "code"}, baseColumns()...), dlCols...)
	vals := append(append([]any{number, conferenceCode(conf, number)}, baseValues(conf, confStr(conf, "website"))...), dlVals...)
	sql := fmt.Sprintf("INSERT INTO conferences (%s) VALUES (%s) RETURNING %s",
		strings.Join(cols, ", "), params(len(cols)), deadlineReturning())
	targets := deadlineScanTargets()
	if err := tx.QueryRow(ctx, sql, vals...).Scan(targets...); err != nil {
		return nil, nil, fmt.Errorf("insert conference: %w", err)
	}
	return &SaveConferenceResult{Success: true, WasInserted: true, ConfID: number}, scanDeadlines(targets), nil
}
