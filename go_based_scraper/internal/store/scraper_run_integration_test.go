// Integration tests for scraper_runs.
//go:build integration

package store

import (
	"context"
	"testing"
)

// TestScraperRunRoundTrip exercises insert -> heartbeat -> finalize, the happy
// path a real scrape run takes.
func TestScraperRunRoundTrip(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)

	meta := RunMeta{CommitSHA: "deadbeef", GithubRunID: "42", TriggerSource: "github-action"}
	id, err := InsertScraperRun(ctx, p, meta)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero run id")
	}

	counters := RunCounters{CandidatesFound: 3, CandidatesProcessed: 3, ExtractionAttempts: 2, Inserted: 1, QuotaExhausted: true}
	if err := HeartbeatScraperRun(ctx, p, id, counters); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}

	errMsg := "transient index load failure"
	if err := FinalizeScraperRun(ctx, p, id, RunStatusCompleted, counters, &errMsg); err != nil {
		t.Fatalf("finalize: %v", err)
	}
}
