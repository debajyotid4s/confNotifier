// Pending-announcement recovery: Python's notify_pending at the end of a run.
package pipeline

import (
	"context"
	"time"

	"confnotifier/internal/notify"
	"confnotifier/internal/store"
)

// notifyInterMessagePause keeps the sweep at Telegram's ~1 msg/sec politeness.
const notifyInterMessagePause = 2 * time.Second

// pendingSource adapts the store's pending rows to the notifier's shape.
type pendingSource struct{ pool *store.Pool }

func (s pendingSource) LoadPending(ctx context.Context) ([]notify.PendingRow, error) {
	rows, err := store.LoadUnnotifiedConferences(ctx, s.pool, notify.NotifyWindowDays)
	if err != nil {
		return nil, err
	}
	out := make([]notify.PendingRow, 0, len(rows))
	for _, c := range rows {
		row := notify.PendingRow{
			ID: c.ID, Title: c.Title, Website: c.Website,
			City: stringOr(c.City), Organizer: stringOr(c.Organizer),
			Category: stringOr(c.Category), Description: stringOr(c.Description),
			DateEnd: c.DateEnd,
		}
		if c.DateStart != nil {
			row.DateStart = *c.DateStart
		}
		for _, d := range c.Deadlines {
			row.Deadlines = append(row.Deadlines, notify.DeadlinePair{Type: d.Type, Date: d.Date, Label: d.Label})
		}
		out = append(out, row)
	}
	return out, nil
}

// notifiedMarker flags a conference as announced after its post is accepted.
type notifiedMarker struct{ pool *store.Pool }

func (m notifiedMarker) MarkNotified(ctx context.Context, confID int) error {
	return store.MarkNotified(ctx, m.pool, confID)
}

// sweepPending announces every conference still flagged unannounced. A post
// that failed in an earlier run (Telegram down, API error) is retried here
// instead of waiting for a re-discovery that may never come. Past conferences
// are marked notified first so they are never announced after they started.
//
// Dry-run posts nothing and writes nothing.
func (r *Runner) sweepPending(ctx context.Context) int {
	if r.dryRun || r.pool == nil || r.notifier == nil {
		return 0
	}
	if n, err := store.MarkPastConferencesNotified(ctx, r.pool); err != nil {
		r.logger.Printf("notify_pending: mark past conferences: %v", err)
	} else if n > 0 {
		r.logger.Printf("notify_pending: marked %d past conference(s) as notified", n)
	}
	notifyFn := func(ctx context.Context, conf map[string]any) (int, error) {
		ok, err := r.notifier.Notify(ctx, conf)
		if err != nil || !ok {
			return 0, err
		}
		return 1, nil
	}
	sent := notify.PendingSweep(ctx, pendingSource{r.pool}, notifiedMarker{r.pool},
		notifyFn, notifyInterMessagePause)
	if sent > 0 {
		r.stats.AddNotifications(sent)
		r.logger.Printf("notify_pending: delivered %d previously unnotified conference(s)", sent)
	}
	return sent
}

// stringOr renders an optional string column as a plain string.
func stringOr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
