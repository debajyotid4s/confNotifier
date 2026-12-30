// Integration tests for the delivery worker against a real Postgres. The
// pusher is still a fake (no Firebase), so these exercise the real claim /
// record / transition SQL while controlling the send outcome.
//go:build integration

package notify

import (
	"context"
	"crypto/rand"
	"encoding/base64"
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

// newToken returns a random string shaped like a real FCM token, which is not a
// UUID.
func newToken() string {
	b := make([]byte, 96)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "dQw4w9WgXcQ:APA91b" + base64.RawURLEncoding.EncodeToString(b)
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
	if _, err := d.pump(context.Background()); err != nil {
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

	id := enqueue(t, p, "urgent", "deadline!", newToken(), "")
	d := NewDispatcher(p, &fakePusher{fail: true}, time.Minute, nil, nil)
	if _, err := d.pump(context.Background()); err != nil {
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

	token := newToken()
	seedUserAndToken(t, p, token)
	id := enqueue(t, p, "urgent", "deadline!", token, "")

	d := NewDispatcher(p, &fakePusher{dead: map[string]bool{token: true}}, time.Minute, nil, nil)
	if _, err := d.pump(context.Background()); err != nil {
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

	id := enqueue(t, p, "urgent", "stuck", newToken(), "")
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

// TestRunDrainsTheQueue: everything due goes out at once, not one push per poll.
func TestRunDrainsTheQueue(t *testing.T) {
	p := testNotifyPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)
	for range 20 {
		enqueue(t, p, "bookmarks", "deadline!", newToken(), "")
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = NewDispatcher(p, &fakePusher{}, time.Hour, nil, nil).Run(ctx)
	}()
	left := -1
	for deadline := time.Now().Add(10 * time.Second); left != 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if err := p.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE status <> 'delivered'").Scan(&left); err != nil {
			t.Fatal(err)
		}
	}
	cancel()
	<-stopped
	if left != 0 {
		t.Errorf("%d of 20 pushes still waiting", left)
	}
}

// TestDrain: it returns once every push has reached its end, retries included, and
// leaves a push that is not due yet neither lost nor waiting forever.
func TestDrain(t *testing.T) {
	p := testNotifyPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := NewDispatcher(p, &fakePusher{}, time.Hour, nil, nil).Drain(ctx); err != nil {
		t.Fatalf("empty outbox: %v", err)
	}
	sent, later := enqueue(t, p, "bookmarks", "now", newToken(), ""), enqueue(t, p, "bookmarks", "later", newToken(), "")
	if _, err := p.Exec(ctx, "UPDATE outbox SET next_attempt_at = now() + interval '1 second' WHERE id = $1", later); err != nil {
		t.Fatal(err)
	}
	if err := NewDispatcher(p, &fakePusher{}, 100*time.Millisecond, nil, nil).Drain(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{sent, later} {
		if got := outboxStatus(t, p, id); got != store.OutboxDelivered {
			t.Errorf("push %d = %s, want delivered", id, got)
		}
	}
	id := enqueue(t, p, "bookmarks", "never", newToken(), "")
	clock := time.Now()
	now := func() time.Time { clock = clock.Add(time.Hour); return clock } // skips the waiting between tries
	if err := NewDispatcher(p, &fakePusher{fail: true}, 10*time.Millisecond, now, nil).Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if got := outboxStatus(t, p, id); got != store.OutboxFailed {
		t.Errorf("status = %s, want failed after the last try", got)
	}
}
