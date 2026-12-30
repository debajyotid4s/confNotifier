// Outbox maintenance: stale-delivery reclaim.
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

// orDefault returns v, or def when v is nil.
func orDefault(v *string, def string) string {
	if v == nil {
		return def
	}
	return *v
}

// OutboxEmpty reports whether every queued push has reached its final state.
func OutboxEmpty(ctx context.Context, p *Pool) (bool, error) {
	var empty bool
	if err := p.QueryRow(ctx, "SELECT NOT EXISTS (SELECT 1 FROM outbox WHERE status IN ('pending', 'delivering'))").Scan(&empty); err != nil {
		return false, fmt.Errorf("outbox empty: %w", err)
	}
	return empty, nil
}
