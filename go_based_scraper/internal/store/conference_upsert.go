// Upsert half of save_conference.
package store

import (
	"context"
	"fmt"
	"strings"
)

// upsertConference inserts (or refreshes) the conference row and returns the
// rows' final deadline values — the COALESCE result, not the extraction input —
// so the child-table sync sees exactly what the wide columns now hold.
func upsertConference(ctx context.Context, tx sqlExecer, conf map[string]any) (*SaveConferenceResult, map[string]any, error) {
	website := confStr(conf, "website")
	dlCols, dlVals := deadlineColumns(conf)
	allCols := append(baseColumns(), dlCols...)
	vals := append(baseValues(conf, website), dlVals...)
	sql := fmt.Sprintf(`
		INSERT INTO conferences (%s)
		VALUES (%s)
		ON CONFLICT (website, date_start) DO UPDATE SET
			%s,
			%s,
			title = COALESCE(EXCLUDED.title, conferences.title),
			date_end = COALESCE(EXCLUDED.date_end, conferences.date_end),
			city = COALESCE(EXCLUDED.city, conferences.city),
			organizer = COALESCE(EXCLUDED.organizer, conferences.organizer),
			category = COALESCE(EXCLUDED.category, conferences.category),
			description = COALESCE(EXCLUDED.description, conferences.description),
			updated_at = NOW()
		RETURNING created_at = updated_at AS inserted, id, %s
	`, strings.Join(allCols, ", "),
		params(len(allCols)),
		deadlineSetClause(),
		deadlinePreviousSetClause(),
		deadlineReturning())

	var inserted bool
	var confID int
	targets := append([]any{&inserted, &confID}, deadlineScanTargets()...)
	if err := tx.QueryRow(ctx, sql, vals...).Scan(targets...); err != nil {
		return nil, nil, fmt.Errorf("upsert conference: %w", err)
	}
	res := &SaveConferenceResult{Success: confID != 0, WasInserted: inserted, ConfID: confID}
	return res, scanDeadlines(targets[2:]), nil
}
