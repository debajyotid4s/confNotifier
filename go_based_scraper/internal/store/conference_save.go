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
// existingID > 0, or the same website and start date are saved already, the
// extraction is merged into that row. Otherwise it is a new conference and gets the
// next number.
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

	if existingID == 0 {
		if existingID, err = savedAt(ctx, tx, confStr(conf, "website"), confStr(conf, "date_start")); err != nil {
			return nil, err
		}
	}
	save := insertConference
	if existingID > 0 {
		save = func(ctx context.Context, tx DB, conf map[string]any) (*SaveConferenceResult, map[string]any, error) {
			return updateConference(ctx, tx, conf, existingID)
		}
	}
	res, effective, err := save(ctx, tx, conf)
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

// updateConference merges a fresh extraction into a saved conference. Only values
// that are there overwrite, so a thin re-extraction never erases stored detail.
// A deadline never moves back: a second page still quoting the date from before an
// extension must not undo it. Only the recheck, which reads the conference's own
// page, may correct a deadline backwards.
func updateConference(ctx context.Context, tx DB, conf map[string]any, existingID int) (*SaveConferenceResult, map[string]any, error) {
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
		// The later date wins. The one it moved from is kept once: a second
		// extension does not overwrite the original date.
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
	log.Printf("save_conference: updated conference id=%d", existingID)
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
