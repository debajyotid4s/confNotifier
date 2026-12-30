// save_conference: one transaction for both deadline representations.
package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5"
)

// SaveConferenceResult holds the result of save_conference.
type SaveConferenceResult struct {
	Success     bool
	WasInserted bool
	ConfID      int
}

// SaveConference inserts or updates one conference and keeps the indexed
// conference_deadlines child table in step, in the same transaction. When
// existingID > 0 the extraction is merged into that row (edition-merge);
// otherwise it upserts on (website, date_start).
//
// The API reads conference_deadlines first and falls back to the wide columns,
// so writing only the wide columns would leave users seeing the old deadline
// while the scraper reports the extension as saved.
func SaveConference(ctx context.Context, p *Pool, conf map[string]any, existingID int) (*SaveConferenceResult, error) {
	tx, err := p.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin conference save: %w", err)
	}
	defer tx.Rollback(ctx) // no-op once committed

	var (
		res       *SaveConferenceResult
		effective map[string]any
	)
	if existingID > 0 {
		res, effective, err = updateConference(ctx, tx, conf, existingID)
	} else {
		res, effective, err = upsertConference(ctx, tx, conf)
	}
	if err != nil {
		return nil, err
	}
	if !res.Success || res.ConfID == 0 {
		return res, nil
	}
	// Both representations commit together: a child-row failure rolls the
	// conference row back too, so the next run retries instead of leaving the
	// child table stale.
	if err := syncDeadlineRows(ctx, tx, res.ConfID, effective, conf); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit conference save: %w", err)
	}
	return res, nil
}

// updateConference merges a fresh extraction into the conference row found by
// edition identity (existingID). Only non-NULL new values overwrite, so a thin
// re-extraction never erases stored detail, and a deadline never moves
// back. Mirrors Python _update_conference otherwise.
func updateConference(ctx context.Context, tx sqlExecer, conf map[string]any, existingID int) (*SaveConferenceResult, map[string]any, error) {
	dlCols, dlVals := deadlineColumns(conf)
	args := make([]any, 0, len(dlVals)+8)
	setParts := make([]string, 0, len(dlCols)+8)
	add := func(col string, val any) {
		args = append(args, val)
		setParts = append(setParts, fmt.Sprintf("%s = COALESCE($%d, %s)", col, len(args), col))
	}
	for i, col := range dlCols {
		if !strings.HasSuffix(col, "_deadline") {
			add(col, dlVals[i])
			continue
		}
		// The later date wins, and the one it moved from is kept once, exactly as
		// in the upsert (deadlineSetClause, deadlinePreviousSetClause).
		args = append(args, dlVals[i])
		setParts = append(setParts,
			fmt.Sprintf("%[1]s = GREATEST($%[2]d, %[1]s)", col, len(args)),
			fmt.Sprintf("%[1]s_previous = CASE WHEN $%[2]d > %[1]s AND %[1]s_previous IS NULL "+
				"THEN %[1]s ELSE %[1]s_previous END", col, len(args)))
	}
	for _, col := range []string{"title", "date_start", "date_end", "city", "organizer", "category", "description"} {
		add(col, nullIfEmpty(confStr(conf, col)))
	}
	setParts = append(setParts, "updated_at = NOW()")
	args = append(args, existingID)
	sql := fmt.Sprintf("UPDATE conferences SET %s WHERE id = $%d RETURNING id, %s",
		strings.Join(setParts, ", "), len(args), deadlineReturning())

	var confID int
	targets := append([]any{&confID}, deadlineScanTargets()...)
	if err := tx.QueryRow(ctx, sql, args...).Scan(targets...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &SaveConferenceResult{Success: false}, nil, nil
		}
		return nil, nil, fmt.Errorf("merge conference %d: %w", existingID, err)
	}
	log.Printf("save_conference: merged duplicate edition into conference id=%d", existingID)
	return &SaveConferenceResult{Success: true, WasInserted: false, ConfID: confID},
		scanDeadlines(targets[1:]), nil
}

// nullIfEmpty turns "" into nil so COALESCE keeps the stored value.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
