// Integration tests for the delivery worker against a real Postgres. The
// pusher is still a fake (no Firebase), so these exercise the real claim /
// record / transition SQL while controlling the send outcome.
//go:build integration

package notify

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"confnotifier/internal/store"
)

func testNotifyPool(t *testing.T) *store.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	t.Setenv("DATABASE_URL", dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	return p
}

func drainOutbox(t *testing.T, p *store.Pool) {
	t.Helper()
	if _, err := p.Exec(context.Background(), "DELETE FROM outbox"); err != nil {
		t.Fatalf("drain outbox: %v", err)
	}
}

func enqueue(t *testing.T, p *store.Pool, kind, body, token, topic string) int64 {
	t.Helper()
	id, err := store.EnqueueOutbox(context.Background(), p, kind, body,
		ptrTo(token), ptrTo(topic), ptrTo("Call4Paper"), nil, nil)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	return id
}

func ptrTo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// uuid4 returns a random UUID string, valid for the outbox.device_token (UUID)
// column and the device_tokens FK.
func uuid4() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x0f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func outboxStatus(t *testing.T, p *store.Pool, id int64) string {
	t.Helper()
	var status string
	if err := p.QueryRow(context.Background(), "SELECT status FROM outbox WHERE id = $1", id).Scan(&status); err != nil {
		t.Fatalf("status: %v", err)
	}
	return status
}

func attemptStatuses(t *testing.T, p *store.Pool, id int64) []string {
	t.Helper()
	rows, err := p.Query(context.Background(),
		"SELECT status FROM delivery_attempts WHERE outbox_id = $1 ORDER BY attempt", id)
	if err != nil {
		t.Fatalf("attempts: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan attempt: %v", err)
		}
		out = append(out, s)
	}
	return out
}

func tokenExists(t *testing.T, p *store.Pool, token string) bool {
	t.Helper()
	var ok bool
	if err := p.QueryRow(context.Background(),
		"SELECT EXISTS(SELECT 1 FROM device_tokens WHERE fcm_token = $1)", token).Scan(&ok); err != nil {
		t.Fatalf("token exists: %v", err)
	}
	return ok
}

func seedUserAndToken(t *testing.T, p *store.Pool, token string) {
	t.Helper()
	ctx := context.Background()
	uid := "11111111-1111-1111-1111-111111111111"
	if _, err := p.Exec(ctx,
		"INSERT INTO users (id, email, username) VALUES ($1, $2, $3) "+
			"ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email",
		uid, token+"@t.test", "user-"+token); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := p.Exec(ctx,
		"INSERT INTO device_tokens (id, user_id, fcm_token) VALUES (gen_random_uuid(), $1, $2) "+
			"ON CONFLICT (fcm_token) DO NOTHING", uid, token); err != nil {
		t.Fatalf("seed token: %v", err)
	}
}

// TestDispatchTopicDelivered: a topic row is claimed, delivered, stamped
// delivered, and a success attempt is recorded.
func TestDispatchTopicDelivered(t *testing.T) {
	p := testNotifyPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)

	id := enqueue(t, p, "digest", "morning copy", "", "all_users")
	d := NewDispatcher(p, &fakePusher{}, time.Minute, nil, nil)
	if err := d.pump(context.Background()); err != nil {
		t.Fatalf("pump: %v", err)
	}
	if got := outboxStatus(t, p, id); got != store.OutboxDelivered {
		t.Errorf("status = %s, want delivered", got)
	}
	if a := attemptStatuses(t, p, id); len(a) != 1 || a[0] != store.AttemptSuccess {
		t.Errorf("attempts = %v, want one success", a)
	}
}

// TestDispatchTargetedTransient: a targeted push that errors is re-queued
// (pending) with a temporary_failure attempt, so the outbox retries it.
func TestDispatchTargetedTransient(t *testing.T) {
	p := testNotifyPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)

	id := enqueue(t, p, "urgent", "deadline!", uuid4(), "")
	d := NewDispatcher(p, &fakePusher{failMulti: true}, time.Minute, nil, nil)
	if err := d.pump(context.Background()); err != nil {
		t.Fatalf("pump: %v", err)
	}
	if got := outboxStatus(t, p, id); got != store.OutboxPending {
		t.Errorf("status = %s, want pending (re-queued)", got)
	}
	if a := attemptStatuses(t, p, id); len(a) != 1 || a[0] != store.AttemptTemporaryFailure {
		t.Errorf("attempts = %v, want one temporary_failure", a)
	}
}

// TestDispatchTargetedPermanent: a token FCM reports dead is dead-lettered in
// one step (failed) with a permanent_failure attempt, and the token is pruned
// so it is not re-enqueued and re-failed on future pushes.
func TestDispatchTargetedPermanent(t *testing.T) {
	p := testNotifyPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)

	token := uuid4()
	seedUserAndToken(t, p, token)
	id := enqueue(t, p, "urgent", "deadline!", token, "")

	d := NewDispatcher(p, &fakePusher{dead: map[string]bool{token: true}}, time.Minute, nil, nil)
	if err := d.pump(context.Background()); err != nil {
		t.Fatalf("pump: %v", err)
	}
	if got := outboxStatus(t, p, id); got != store.OutboxFailed {
		t.Errorf("status = %s, want failed (dead-lettered)", got)
	}
	if a := attemptStatuses(t, p, id); len(a) != 1 || a[0] != store.AttemptPermanentFailure {
		t.Errorf("attempts = %v, want one permanent_failure", a)
	}
	if tokenExists(t, p, token) {
		t.Error("the dead token should have been pruned")
	}
}

// TestDispatchReconcileReclaimsStuckDelivering: a row a crashed worker left in
// 'delivering' (updated_at old) is returned to 'pending' by Reconcile.
func TestDispatchReconcileReclaimsStuckDelivering(t *testing.T) {
	p := testNotifyPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)

	id := enqueue(t, p, "urgent", "stuck", uuid4(), "")
	if _, err := p.Exec(context.Background(),
		"UPDATE outbox SET status = 'delivering', updated_at = NOW() - interval '1 hour' WHERE id = $1", id); err != nil {
		t.Fatalf("stall row: %v", err)
	}

	d := NewDispatcher(p, &fakePusher{}, time.Minute, nil, nil)
	n, err := d.Reconcile(context.Background())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n != 1 {
		t.Errorf("reclaimed = %d, want 1", n)
	}
	if got := outboxStatus(t, p, id); got != store.OutboxPending {
		t.Errorf("status = %s, want pending after reconcile", got)
	}
}
