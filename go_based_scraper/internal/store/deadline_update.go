// A validated deadline move, written to both representations in one transaction.
package store

import (
	"context"
	"fmt"
)

// ApplyDeadlineUpdate writes one deadline change: the new date and label, the
// previous date (recorded once, never overwritten), and the verification
// timestamp — to the wide column and the indexed child row together.
// Mirrors scraper/verifier/persist._apply_updates for a single field.
func ApplyDeadlineUpdate(ctx context.Context, p *Pool, confID int, typ, date, label string) error {
	if !isDeadlineType(typ) {
		return fmt.Errorf("apply deadline update: unknown deadline type %q", typ)
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return fmt.Errorf("apply deadline update %d/%s: %w", confID, typ, err)
	}
	defer tx.Rollback(ctx) // no-op once committed

	// $1 new date, $2 new label, $3 new date again (for the previous CASE).
	if _, err := tx.Exec(ctx, wideDeadlineUpdateSQL(typ), date, label, date, confID); err != nil {
		return fmt.Errorf("update conference %d/%s: %w", confID, typ, err)
	}
	if _, err := tx.Exec(ctx, deadlineUpsertSQL, confID, typ, date, nullIfEmpty(label)); err != nil {
		return fmt.Errorf("sync deadline row %d/%s: %w", confID, typ, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit deadline update %d/%s: %w", confID, typ, err)
	}
	return nil
}

// wideDeadlineUpdateSQL builds the column-specific UPDATE. typ is validated
// against DeadlineTypes first, so no caller input reaches the SQL text.
func wideDeadlineUpdateSQL(typ string) string {
	date, label, prev := typ+"_deadline", typ+"_deadline_label", typ+"_deadline_previous"
	return "UPDATE conferences SET " +
		date + " = $1, " + label + " = $2, " +
		prev + " = CASE WHEN " + date + " IS NOT NULL AND " + date + " != $3 " +
		"AND " + prev + " IS NULL THEN " + date + " ELSE " + prev + " END, " +
		"deadline_last_verified = NOW() WHERE id = $4"
}

func isDeadlineType(typ string) bool {
	for _, t := range DeadlineTypes {
		if t == typ {
			return true
		}
	}
	return false
}
