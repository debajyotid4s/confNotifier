// The all-or-nothing guarantees: every operation that writes more than one row
// either saves everything or, when any part fails, nothing.
//go:build integration

package store

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func count(t *testing.T, p *Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := p.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// breakInserts makes every INSERT into table fail until the test ends, as a full
// disk or a lost connection would in the middle of a transaction.
func breakInserts(t *testing.T, p *Pool, table string) {
	t.Helper()
	exec := func(sql string) {
		if _, err := p.Exec(context.Background(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec("CREATE OR REPLACE FUNCTION test_break() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'broken'; END $$")
	exec("CREATE TRIGGER test_break BEFORE INSERT ON " + table + " FOR EACH ROW EXECUTE FUNCTION test_break()")
	t.Cleanup(func() { exec("DROP TRIGGER test_break ON " + table) })
}

func TestRunOnce(t *testing.T) {
	p := testPool(t)
	defer p.Close()
	ctx := context.Background()
	clean := func() { _, _ = p.Exec(ctx, "DELETE FROM daily_tasks WHERE task_name = 'test:once'") }
	clean()
	defer clean()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	run := func(since time.Time, worked bool, err error) (bool, error) {
		return RunOnce(ctx, p, "test:once", since, func(pgx.Tx) (bool, error) { return worked, err })
	}

	// Neither a failure nor an empty run uses up the day.
	if ran, err := run(today, true, errors.New("boom")); ran || err == nil {
		t.Errorf("failing job = %v, %v", ran, err)
	}
	if ran, err := run(today, false, nil); ran || err != nil {
		t.Errorf("empty job = %v, %v", ran, err)
	}

	// Of many callers at the same moment exactly one runs the job.
	var ran atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, err := RunOnce(ctx, p, "test:once", today, func(pgx.Tx) (bool, error) {
				ran.Add(1)
				time.Sleep(50 * time.Millisecond)
				return true, nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if ran.Load() != 1 {
		t.Errorf("the job ran %d times, want 1", ran.Load())
	}
	if again, _ := run(today.AddDate(0, 0, 1), true, nil); !again {
		t.Error("the job should run again the next day")
	}
}

// TestFinishDeliveryIsAtomic: when the audit row cannot be written, the push is not
// marked as sent and the device is not forgotten.
func TestFinishDeliveryIsAtomic(t *testing.T) {
	p := testPool(t)
	defer p.Close()
	ctx := context.Background()
	drainOutbox(ctx, p)
	defer drainOutbox(ctx, p)
	defer p.Exec(ctx, "DELETE FROM users WHERE email = 'atomic@example.org'")
	const token = "dQw4:APA91b-atomic"
	if _, err := p.Exec(ctx, "WITH u AS (INSERT INTO users (email, username) VALUES ('atomic@example.org', 'atomic') RETURNING id) "+
		"INSERT INTO device_tokens (user_id, fcm_token) SELECT id, $1 FROM u", token); err != nil {
		t.Fatal(err)
	}
	if _, err := EnqueueOutbox(ctx, p, "bookmarks", "body", sptr(token), nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	row, err := ClaimOutbox(ctx, p, time.Now())
	if err != nil || row == nil {
		t.Fatalf("claim = %v, %v", row, err)
	}
	gone := Delivery{AttemptPermanentFailure, "unregistered"}
	state := func() [3]int {
		return [3]int{count(t, p, "SELECT count(*) FROM outbox WHERE status = 'failed'"),
			count(t, p, "SELECT count(*) FROM delivery_attempts"),
			count(t, p, "SELECT count(*) FROM device_tokens WHERE fcm_token = $1", token)}
	}
	t.Run("broken", func(t *testing.T) {
		breakInserts(t, p, "delivery_attempts")
		if err := FinishDelivery(ctx, p, row, gone, time.Now()); err == nil {
			t.Error("want an error")
		}
		if got := state(); got != [3]int{0, 0, 1} {
			t.Errorf("after the failure: failed, attempts, devices = %v, want 0 0 1", got)
		}
	})
	if err := FinishDelivery(ctx, p, row, gone, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != [3]int{1, 1, 0} {
		t.Errorf("failed, attempts, devices = %v, want 1 1 0", got)
	}
	// A late report for the same try changes nothing.
	if err := FinishDelivery(ctx, p, row, Delivery{Status: AttemptSuccess}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != [3]int{1, 1, 0} {
		t.Errorf("after a late report = %v, want no change", got)
	}
}
