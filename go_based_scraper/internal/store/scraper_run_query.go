// Abandoned-run query. Split out of scraper_run.go so each file stays small.
package store

import (
	"context"
	"fmt"
	"time"
)

// LoadAbandonedRuns returns runs left in 'running' whose last heartbeat is older
// than staleAfter — i.e. a crash left them open. Used by operators to tell an
// active job from an abandoned one.
func LoadAbandonedRuns(ctx context.Context, p *Pool, staleAfter time.Duration) ([]ScraperRun, error) {
	// Compute the cutoff in Go and pass it as a single timestamptz param. This
	// avoids a timestamptz - interval operator-resolution pitfall and treats a
	// NULL heartbeat_at as abandoned via COALESCE to the (also stale) start.
	cutoff := time.Now().UTC().Add(-staleAfter)
	rows, err := p.Query(ctx, `
		SELECT id, status, started_at, heartbeat_at, finished_at, commit_sha,
		       github_run_id, trigger_source, dry_run, candidates_found,
               candidates_processed, extraction_attempts, inserted, updated, merged,
               tba, skipped, failed, notifications_sent, quota_exhausted, error_summary
		FROM scraper_runs
		WHERE status = 'running' AND COALESCE(heartbeat_at, started_at) < $1
		ORDER BY started_at DESC`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("load abandoned runs: %w", err)
	}
	defer rows.Close()
	var out []ScraperRun
	for rows.Next() {
		var r ScraperRun
		if err := rows.Scan(&r.ID, &r.Status, &r.StartedAt, &r.HeartbeatAt, &r.FinishedAt,
			&r.CommitSHA, &r.GithubRunID, &r.TriggerSource, &r.DryRun,
			&r.CandidatesFound, &r.CandidatesProcessed, &r.ExtractionAttempts,
			&r.Inserted, &r.Updated, &r.Merged, &r.TBA, &r.Skipped, &r.Failed,
			&r.NotificationsSent, &r.QuotaExhausted, &r.ErrorSummary); err != nil {
			return nil, fmt.Errorf("scan abandoned run: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
