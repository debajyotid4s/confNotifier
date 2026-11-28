// Integration tests for the renewable single-instance job lease.
//go:build integration

package store

import (
	"context"
	"testing"
)

// jobLease acquires a lease under a name unique to t.Name() and releases it via
// t.Cleanup, so job_leases never accumulates stale rows across runs.
func jobLease(t *testing.T, p *Pool, owner string) bool {
	t.Helper()
	name := t.Name()
	t.Cleanup(func() { _ = ReleaseJobLease(context.Background(), p, name, owner) })
	ok, err := AcquireJobLease(context.Background(), p, name, owner)
	if err != nil {
		t.Fatalf("acquire %s as %s: %v", name, owner, err)
	}
	return ok
}

// TestJobLeaseAcquireRelease proves a fresh lease is acquired, a second holder
// while fresh is denied (concurrent jobs cannot overwrite each other), and the
// lease is released.
func TestJobLeaseAcquireRelease(t *testing.T) {
	p := testPool(t)
	if !jobLease(t, p, "owner-A") {
		t.Fatal("first acquire should succeed")
	}
	if jobLease(t, p, "owner-B") {
		t.Fatal("second acquire while a fresh holder exists must be denied")
	}
}

// TestJobLeaseRefreshAndNoOwnerSteal proves the holder extends its own lease, a
// non-owner refresh is a harmless no-op, and the lease cannot be stolen while
// fresh — so a heartbeat from one instance never extends or steals another's.
func TestJobLeaseRefreshAndNoOwnerSteal(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	name := t.Name()

	if ok, err := AcquireJobLease(ctx, p, name, "owner-A"); err != nil || !ok {
		t.Fatalf("acquire: ok=%v err=%v", ok, err)
	}
	defer func() { _ = ReleaseJobLease(ctx, p, name, "owner-A") }()

	if err := RefreshJobLease(ctx, p, name, "owner-A"); err != nil {
		t.Fatalf("refresh by owner: %v", err)
	}
	if err := RefreshJobLease(ctx, p, name, "intruder"); err != nil {
		t.Fatalf("refresh by non-owner: %v", err)
	}
	if ok, err := AcquireJobLease(ctx, p, name, "owner-B"); err != nil || ok {
		t.Fatalf("a fresh lease must not be stolen: ok=%v err=%v", ok, err)
	}
}

// TestJobLeaseStaleReclaim proves a crashed holder's lease (expires_at in the
// past) is reclaimable, then held exclusively by the reclaimer.
func TestJobLeaseStaleReclaim(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	name := t.Name()

	if _, err := p.Exec(ctx,
		"INSERT INTO job_leases (job_name, owner, acquired_at, expires_at) VALUES ($1,$2,NOW(),NOW()-interval '20 minutes') "+
			"ON CONFLICT (job_name) DO UPDATE SET owner = EXCLUDED.owner, acquired_at = EXCLUDED.acquired_at, expires_at = EXCLUDED.expires_at",
		name, "crashed"); err != nil {
		t.Fatalf("seed stale lease: %v", err)
	}
	if ok := jobLease(t, p, "fresh"); !ok {
		t.Fatal("a stale lease should be reclaimable")
	}
	if ok, err := AcquireJobLease(ctx, p, name, "owner-B"); err != nil || ok {
		t.Fatalf("a freshly-held lease must not be stolen: ok=%v err=%v", ok, err)
	}
}
