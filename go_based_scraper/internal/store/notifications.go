// Notification logging: record per-user deadline alerts so they are not
// repeated. Backed by the notification_log table.
package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// NotificationEntry is one alert a user is being sent.
type NotificationEntry struct {
	UserID       string
	ConferenceID int
	DeadlineType string
	DeadlineDate time.Time
	Reason       string
}

// logNotification adds one entry to the batch. A 'changed' alert supersedes the
// 'approaching' one for the same deadline, so the user is not told twice. An
// 'approaching' alert repeats daily, so a repeat moves notified_at to now.
func logNotification(batch *pgx.Batch, e NotificationEntry) {
	if e.Reason == "changed" {
		batch.Queue("DELETE FROM notification_log WHERE user_id = $1 AND conference_id = $2 "+
			"AND deadline_type = $3 AND reason = 'approaching'",
			e.UserID, e.ConferenceID, e.DeadlineType)
	}
	batch.Queue("INSERT INTO notification_log (user_id, conference_id, deadline_type, deadline_date, reason) "+
		"VALUES ($1, $2, $3, $4, $5) "+
		"ON CONFLICT (user_id, conference_id, deadline_type, reason, deadline_date) DO UPDATE SET notified_at = now()",
		e.UserID, e.ConferenceID, e.DeadlineType, e.DeadlineDate, e.Reason)
}

// Push is one notification for one device.
type Push struct {
	Kind        string
	Title       string
	Body        string
	Data        string // JSON
	DeviceToken string
}

// EnqueuePushes queues device pushes and logs the alerts they carry, all or none: an
// alert is never logged without being queued, or the reverse.
func EnqueuePushes(ctx context.Context, db DB, pushes []Push, alerts []NotificationEntry) error {
	batch := &pgx.Batch{}
	for _, push := range pushes {
		batch.Queue("INSERT INTO outbox (kind, title, body, data, device_token) VALUES ($1, $2, $3, $4, $5)",
			push.Kind, push.Title, push.Body, push.Data, push.DeviceToken)
	}
	for _, alert := range alerts {
		logNotification(batch, alert)
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		return tx.SendBatch(ctx, batch).Close()
	})
}
