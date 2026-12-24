// Outbox maintenance: stale-delivery reclaim and dead-token pruning.
// Split out of outbox.go so each file stays small.
package store

import (
	"context"
	"fmt"
	"time"
)

// ReclaimStaleDeliveries returns rows a crashed worker left stuck in
// 'delivering'. A claimed row's updated_at is stamped at claim time (see
// ClaimOutbox), so any 'delivering' row whose updated_at predates now-threshold
// has no live holder. They are moved back to 'pending' with next_attempt_at set
// to now, so the claim scan picks them up again. It returns the row count
// reclaimed.
func ReclaimStaleDeliveries(ctx context.Context, p *Pool, threshold time.Duration) (int, error) {
	res, err := p.Exec(ctx,
		"UPDATE outbox SET status = 'pending', next_attempt_at = now(), updated_at = NOW() "+
			"WHERE status = 'delivering' AND updated_at < NOW() - make_interval(secs => $1)",
		threshold.Seconds())
	if err != nil {
		return 0, fmt.Errorf("reclaim stale deliveries: %w", err)
	}
	return int(res.RowsAffected()), nil
}

// PruneDeadToken deletes the device token FCM reported as permanently invalid
// (UNREGISTERED). fcm_token is UNIQUE, so this removes exactly one row. Called
// by the delivery worker on a permanent failure so a dead token is not
// re-enqueued and re-failed on every future push.
func PruneDeadToken(ctx context.Context, p *Pool, token string) error {
	if _, err := p.Exec(ctx, "DELETE FROM device_tokens WHERE fcm_token = $1", token); err != nil {
		return fmt.Errorf("prune dead token: %w", err)
	}
	return nil
}

// orDefault returns v, or def when v is nil.
func orDefault(v *string, def string) string {
	if v == nil {
		return def
	}
	return *v
}
