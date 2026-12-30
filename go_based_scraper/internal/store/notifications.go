// Notification logging: record per-user deadline alerts so they are not
// repeated. Backed by the notification_log table.
package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// NotificationEntry is one deadline a user is being told about.
type NotificationEntry struct {
	UserID       string
	ConferenceID int
	DeadlineType string
	DeadlineDate time.Time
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
		batch.Queue("INSERT INTO notification_log (user_id, conference_id, deadline_type, deadline_date, reason) "+
			"VALUES ($1, $2, $3, $4, 'changed') ON CONFLICT DO NOTHING",
			alert.UserID, alert.ConferenceID, alert.DeadlineType, alert.DeadlineDate)
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		return tx.SendBatch(ctx, batch).Close()
	})
}
