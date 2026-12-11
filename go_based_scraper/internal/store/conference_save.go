// save_conference and deadline sync.
package store

import (
	"context"
	"fmt"
	"log"
	"strings"
)

// SaveConferenceResult holds the result of save_conference.
type SaveConferenceResult struct {
	Success     bool
	WasInserted bool
	ConfID      int
}

// SaveConference inserts or updates one conference. When existingID > 0 the
// extraction is merged into that row (edition-merge), mirroring Python's
// _update_conference; otherwise it upserts on (website, date_start).
func SaveConference(ctx context.Context, p *Pool, conf map[string]any, existingID int) (*SaveConferenceResult, error) {
	if existingID > 0 {
		return updateConference(ctx, p, conf, existingID)
	}
	website := confStr(conf, "website")
	dlCols, dlVals := deadlineColumns(conf)
	allCols := baseColumns()
	allCols = append(allCols, dlCols...)
	vals := baseValues(conf, website)
	vals = append(vals, dlVals...)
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
		RETURNING created_at = updated_at AS inserted, id
	`, strings.Join(allCols, ", "),
		params(len(allCols)),
		deadlineSetClause(),
		deadlinePreviousSetClause())

	var inserted bool
	var confID int
	err := p.QueryRow(ctx, sql, vals...).Scan(&inserted, &confID)
	if err != nil {
		return nil, fmt.Errorf("upsert conference: %w", err)
	}
	if confID == 0 {
		return &SaveConferenceResult{Success: false, WasInserted: false, ConfID: 0}, nil
	}
	return &SaveConferenceResult{Success: true, WasInserted: inserted, ConfID: confID}, nil
}

// updateConference merges a fresh extraction into the conference row found by
// edition identity (existingID). Only non-NULL new values overwrite, so a thin
// re-extraction never erases stored detail. Mirrors Python _update_conference.
func updateConference(ctx context.Context, p *Pool, conf map[string]any, existingID int) (*SaveConferenceResult, error) {
	dlCols, dlVals := deadlineColumns(conf)
	args := make([]any, 0, len(dlVals)+8)
	setParts := make([]string, 0, len(dlCols)+8)
	add := func(col string, val any) {
		args = append(args, val)
		setParts = append(setParts, fmt.Sprintf("%s = COALESCE($%d, %s)", col, len(args), col))
	}
	for i, col := range dlCols {
		add(col, dlVals[i])
	}
	for _, col := range []string{"title", "date_start", "date_end", "city", "organizer", "category", "description"} {
		add(col, nullIfEmpty(confStr(conf, col)))
	}
	setParts = append(setParts, "updated_at = NOW()")
	args = append(args, existingID)
	sql := fmt.Sprintf("UPDATE conferences SET %s WHERE id = $%d", strings.Join(setParts, ", "), len(args))
	if _, err := p.Exec(ctx, sql, args...); err != nil {
		return nil, fmt.Errorf("merge conference %d: %w", existingID, err)
	}
	log.Printf("save_conference: merged duplicate edition into conference id=%d", existingID)
	return &SaveConferenceResult{Success: true, WasInserted: false, ConfID: existingID}, nil
}

// nullIfEmpty turns "" into nil so COALESCE keeps the stored value.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
