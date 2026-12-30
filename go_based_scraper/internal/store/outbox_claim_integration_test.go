//go:build integration

package store

import (
	"context"
	"testing"
	"time"
)

// TestClaimOutboxNeverSharesARow: while one worker's claim is not yet committed,
// a second worker must not get the same row, or the push would be sent twice.
func TestClaimOutboxNeverSharesARow(t *testing.T) {
	p := testPool(t)
	defer p.Close()
	ctx := context.Background()
	if _, err := p.Exec(ctx, "DELETE FROM outbox"); err != nil {
		t.Fatal(err)
	}
	topic := "all_users"
	if _, err := EnqueueOutbox(ctx, p, "digest", "only one", nil, &topic, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	first, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Rollback(ctx)
	if _, err := first.Exec(ctx, "SELECT id FROM outbox FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	second := make(chan *OutboxRow, 1)
	go func() {
		row, err := ClaimOutbox(ctx, p, time.Now())
		if err != nil {
			t.Error(err)
		}
		second <- row
	}()
	time.Sleep(300 * time.Millisecond) // the second claim is now waiting, or done
	if _, err := first.Exec(ctx, "UPDATE outbox SET status = 'delivering', attempts = 1"); err != nil {
		t.Fatal(err)
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if row := <-second; row != nil {
		t.Errorf("both workers claimed row %d (attempt %d)", row.ID, row.Attempts)
	}
}
