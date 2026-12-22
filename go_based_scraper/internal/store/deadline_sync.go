// conference_deadlines child-table sync (Python db/conferences/sync.py).
package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// sqlExecer is implemented by both *Pool and pgx.Tx, so a conference write and
// its deadline rows can share one transaction.
type sqlExecer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// syncDeadlineRows keeps the indexed child table in step with the wide columns.
// effective holds the dates that ended up stored (post-COALESCE); conf supplies
// the extraction's labels. A type with no stored date loses its child row, so
// the API's COALESCE falls back to the wide column instead of a stale date.
func syncDeadlineRows(ctx context.Context, db sqlExecer, confID int, effective map[string]any, conf map[string]any) error {
	for _, typ := range DeadlineTypes {
		date := toString(effective[typ+"_deadline"])
		label := toString(effective[typ+"_deadline_label"])
		if label == "" {
			label = confStr(conf, typ+"_deadline_label")
		}
		if date == "" {
			if _, err := db.Exec(ctx,
				"DELETE FROM conference_deadlines WHERE conference_id = $1 AND type = $2",
				confID, typ); err != nil {
				return fmt.Errorf("delete deadline row %d/%s: %w", confID, typ, err)
			}
			continue
		}
		if _, err := db.Exec(ctx, deadlineUpsertSQL, confID, typ, date, nullIfEmpty(label)); err != nil {
			return fmt.Errorf("sync deadline row %d/%s: %w", confID, typ, err)
		}
	}
	return nil
}

// deadlineUpsertSQL records the date a deadline moved *from* the first time it
// changes, and never overwrites that first previous value afterwards. The
// "previous IS NULL" guard matches the wide-column rule, so the API's
// COALESCE(child, wide) always reports the same origin date. (Python's child
// table overwrites on every move; that is the one place this deliberately
// differs, because the API mixes both sources.)
const deadlineUpsertSQL = `INSERT INTO conference_deadlines
		(conference_id, type, deadline, deadline_label)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (conference_id, type) DO UPDATE SET
			deadline_previous = CASE
				WHEN conference_deadlines.deadline IS NOT NULL
				 AND conference_deadlines.deadline != EXCLUDED.deadline
				 AND conference_deadlines.deadline_previous IS NULL
				THEN conference_deadlines.deadline
				ELSE conference_deadlines.deadline_previous END,
			deadline = EXCLUDED.deadline,
			deadline_label = COALESCE(EXCLUDED.deadline_label,
			                          conference_deadlines.deadline_label)`

// deadlineReturning lists every deadline date and label column, in
// DeadlineTypes order, for a RETURNING clause.
func deadlineReturning() string {
	cols := make([]string, 0, 2*len(DeadlineTypes))
	for _, typ := range DeadlineTypes {
		cols = append(cols, typ+"_deadline", typ+"_deadline_label")
	}
	return strings.Join(cols, ", ")
}

// deadlineScanTargets allocates one scan destination per RETURNING column.
func deadlineScanTargets() []any {
	out := make([]any, 0, 2*len(DeadlineTypes))
	for range DeadlineTypes {
		var date, label any
		out = append(out, &date, &label)
	}
	return out
}

// scanDeadlines turns scanned RETURNING values into {type: date, type_label: label}.
func scanDeadlines(targets []any) map[string]any {
	out := make(map[string]any, len(targets))
	for i, typ := range DeadlineTypes {
		out[typ+"_deadline"] = *targets[i*2].(*any)
		out[typ+"_deadline_label"] = *targets[i*2+1].(*any)
	}
	return out
}
