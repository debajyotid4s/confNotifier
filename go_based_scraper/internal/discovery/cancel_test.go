//go:build integration

// A cancelled run must stop, not keep scanning. GitHub Actions cancels
// superseded runs and enforces a job timeout; the scraper also holds a run
// lock and a renewable job lease, so a run that ignores cancellation would
// keep the lock while doing work nobody asked for.
package discovery

import (
	"context"
	"os"
	"testing"
	"time"

	"confnotifier/internal/store"
)

func TestDiscovererRunIsCancellable(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := store.NewPool(ctx)
	if err != nil {
		t.Skipf("db unavailable: %v", err)
	}
	defer pool.Close()

	// Cancel before discovery starts: every phase must bail out immediately.
	cancelled, stop := context.WithCancel(context.Background())
	stop()

	done := make(chan []string, 1)
	go func() {
		cands, _ := New(pool, nil).Run(cancelled)
		done <- cands
	}()

	select {
	case <-done:
		// Returned promptly, which is the point.
	case <-time.After(20 * time.Second):
		t.Fatal("Run ignored a cancelled context and kept scanning")
	}
}
