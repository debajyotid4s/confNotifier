// Durable notification outbox and delivery audit.
//
// The API / scrapers enqueue pushes here instead of sending ad-hoc (Redis was
// dropped; Postgres is the single source of truth). A delivery worker claims
// the oldest due row, sends via FCM, and records exactly one attempt. status
// moves pending -> delivering -> delivered|failed; a row that exhausts
// max_attempts becomes 'failed' (dead) and is never retried.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Outbox delivery lifecycle. Exported so the delivery worker (notify) and the
// API can reference the canonical status strings instead of re-declaring them.
const (
	OutboxPending    = "pending"
	OutboxDelivering = "delivering"
	OutboxDelivered  = "delivered"
	OutboxFailed     = "failed"
)

// Delivery attempt outcomes. Exported so producers/workers (e.g. notify) record
// audit rows with the same canonical strings the worker transitions use.
const (
	AttemptSuccess          = "success"
	AttemptTemporaryFailure = "temporary_failure"
	AttemptPermanentFailure = "permanent_failure"
)

// OutboxRow is one queued notification. device_token is set for a targeted
// push, topic for a broadcast; at least one is always non-null.
type OutboxRow struct {
	ID            int64
	Kind          string
	DeviceToken   *string
	Topic         *string
	Title         *string
	Body          string
	Data          *string
	Priority      string
	Attempts      int
	MaxAttempts   int
	Status        string
	NextAttemptAt *time.Time
	LastError     *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeliveredAt   *time.Time
}

// EnqueueOutbox inserts a pending notification. A broadcast has a non-null
// topic and NULL device_token; a targeted push is the mirror. Returns the new
// row id.
func EnqueueOutbox(ctx context.Context, db DB, kind, body string,
	deviceToken, topic, title, data, priority *string) (int64, error) {
	var id int64
	err := db.QueryRow(ctx,
		"INSERT INTO outbox (kind, body, device_token, topic, title, data, priority) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id",
		kind, body, deviceToken, topic, title, data, orDefault(priority, "normal")).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("enqueue outbox: %w", err)
	}
	return id, nil
}

// ClaimOutbox claims the oldest due row for delivery: it moves the row to
// 'delivering' and counts the attempt. SKIP LOCKED gives concurrent workers different
// rows, never the same one. A row with a NULL next_attempt_at is due now; a re-queued
// row waits for its next_attempt_at. It returns nil when nothing is due.
func ClaimOutbox(ctx context.Context, p *Pool, now time.Time) (*OutboxRow, error) {
	rows, err := p.Query(ctx,
		"UPDATE outbox SET status = 'delivering', attempts = attempts+1, "+
			"next_attempt_at = $1, updated_at = NOW() "+
			"WHERE id = (SELECT id FROM outbox WHERE status = 'pending' "+
			"AND (next_attempt_at IS NULL OR next_attempt_at <= $1) "+
			"ORDER BY created_at ASC LIMIT 1 FOR UPDATE SKIP LOCKED) "+
			"RETURNING id, kind, device_token, topic, title, body, data, priority, "+
			"attempts, max_attempts, status, next_attempt_at, last_error, created_at, updated_at, delivered_at",
		now.UTC())
	if err != nil {
		return nil, fmt.Errorf("claim outbox: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil // nothing due
	}
	var o OutboxRow
	if err := rows.Scan(&o.ID, &o.Kind, &o.DeviceToken, &o.Topic, &o.Title, &o.Body,
		&o.Data, &o.Priority, &o.Attempts, &o.MaxAttempts, &o.Status, &o.NextAttemptAt,
		&o.LastError, &o.CreatedAt, &o.UpdatedAt, &o.DeliveredAt); err != nil {
		return nil, fmt.Errorf("scan claimed outbox: %w", err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("scan claimed outbox: %w", err)
	}
	return &o, nil
}

// Delivery is the outcome of one try to send a claimed row.
type Delivery struct {
	Status string // AttemptSuccess, AttemptTemporaryFailure or AttemptPermanentFailure
	Error  string
}

// FinishDelivery records a try and moves its row on, in one transaction, so the
// audit and the row never disagree:
//   - success: delivered;
//   - temporary failure: queued again with a growing delay, or failed for good
//     once max_attempts is reached;
//   - permanent failure: failed for good, and the device that no longer exists is
//     forgotten.
//
// It does nothing when the row is no longer 'delivering' for this try, because
// another worker took it over (see ReclaimStaleDeliveries).
func FinishDelivery(ctx context.Context, p *Pool, row *OutboxRow, d Delivery, now time.Time) error {
	return p.InTx(ctx, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, "UPDATE outbox SET updated_at = $4::timestamptz, "+
			"status = CASE WHEN $3::text = 'success' THEN 'delivered' "+
			"WHEN $3 = 'permanent_failure' OR attempts >= max_attempts THEN 'failed' ELSE 'pending' END, "+
			"delivered_at = CASE WHEN $3 = 'success' THEN $4::timestamptz END, "+
			"next_attempt_at = $4::timestamptz + make_interval(secs => attempts*180), "+
			"last_error = COALESCE(NULLIF($5, ''), last_error) "+
			"WHERE id = $1 AND attempts = $2 AND status = 'delivering' RETURNING status",
			row.ID, row.Attempts, d.Status, now.UTC(), d.Error).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("finish delivery %d: %w", row.ID, err)
		}
		if _, err := tx.Exec(ctx,
			"INSERT INTO delivery_attempts (outbox_id, attempt, status, provider, error_text) "+
				"VALUES ($1, $2, $3, 'fcm', $4)", row.ID, row.Attempts, d.Status, d.Error); err != nil {
			return fmt.Errorf("record delivery attempt %d: %w", row.ID, err)
		}
		if d.Status == AttemptPermanentFailure && row.DeviceToken != nil {
			if _, err := tx.Exec(ctx, "DELETE FROM device_tokens WHERE fcm_token = $1", *row.DeviceToken); err != nil {
				return fmt.Errorf("forget device: %w", err)
			}
		}
		return nil
	})
}
