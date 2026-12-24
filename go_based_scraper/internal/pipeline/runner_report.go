// Run reporting and persistence: summary logging, scraper_runs lifecycle
// (finalize/heartbeat) and seen_links status flushing. Split out of runner.go
// so each file stays small and single-purpose.
package pipeline

import (
	"context"
	"fmt"
	"strings"
	"time"

	"confnotifier/internal/store"
)

// scraperRunHeartbeatMin throttles scraper_runs upserts so a long run
// doesn't issue one UPDATE per batch flush; progress is still visible
// within a minute.
const scraperRunHeartbeatMin = 60 * time.Second

// firstErr returns the first non-nil of two errors.
func firstErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// logSummary prints the end-of-run report: totals, dry-run would-send count,
// quota state, the seen_links status tally and the scraper_runs outcome.
func (r *Runner) logSummary(found, inserted, updated, merged, tba, notifications, skipped, failed int, runErr error) {
	r.logger.Printf("=== run complete ===")
	r.logger.Printf("  processed : %d candidate(s)", found)
	r.logger.Printf("  saved     : %d new, %d updated, %d merged, %d tba", inserted, updated, merged, tba)
	r.logger.Printf("  notified  : %d telegram post(s)", notifications)
	r.logger.Printf("  skipped   : %d (not conference / stale / duplicate / past / low conf)", skipped)
	r.logger.Printf("  failed    : %d (extraction / save / validation, retryable)", failed)
	if n := r.statusTotals["failed_transient"]; n > 0 {
		r.logger.Printf("  failed_transient (LLM/fetch retries): %d", n)
	}
	if n := r.stats.WouldExtract(); n > 0 {
		r.logger.Printf("  would send: %d page(s) to the model [dry-run, no LLM calls]", n)
	}
	if r.stats.QuotaExhausted() {
		r.logger.Printf("  daily quota (RPD) reached — remaining candidates queued for next run")
	}
	if len(r.statusTotals) > 0 {
		parts := make([]string, 0, len(r.statusTotals))
		for _, status := range []string{"extracted", "not_conference", "low_confidence", "failed_transient"} {
			if c := r.statusTotals[status]; c > 0 {
				parts = append(parts, fmt.Sprintf("%s=%d", status, c))
			}
		}
		r.logger.Printf("  seen_links total: %s", strings.Join(parts, " "))
	}
	if r.runID != 0 {
		if runErr != nil {
			r.logger.Printf("scraper_runs: id %d failed (%v)", r.runID, runErr)
		} else {
			r.logger.Printf("scraper_runs: id %d completed", r.runID)
		}
	}
}

// finalizeRun closes the scraper_runs row: completed, or failed if the run
// could not complete faithfully. Best-effort — a failure here is logged, not
// fatal. In dry-run (runID == 0) there is no row to close.
func (r *Runner) finalizeRun(ctx context.Context, runErr error) {
	if r.runID == 0 {
		return
	}
	status := store.RunStatusCompleted
	var summary *string
	if runErr != nil {
		status = store.RunStatusFailed
		s := runErr.Error()
		summary = &s
	}
	if err := store.FinalizeScraperRun(ctx, r.pool, r.runID, status, r.stats.Counters(), summary); err != nil {
		r.logger.Printf("scraper_runs finalize: %v", err)
	}
}

// heartbeat upserts the scraper_runs row's counters on a time throttle so a
// long run shows progress without one UPDATE per flush.
func (r *Runner) heartbeat(ctx context.Context) {
	if r.runID == 0 {
		return
	}
	now := time.Now().UTC()
	if now.Sub(r.lastHeartbeat) < scraperRunHeartbeatMin {
		return
	}
	r.lastHeartbeat = now
	if err := store.HeartbeatScraperRun(ctx, r.pool, r.runID, r.stats.Counters()); err != nil {
		r.logger.Printf("scraper_runs heartbeat: %v", err)
	}
}

// flushSeenLinks persists buffered seen_links statuses (scraper/pipeline/
// status_writer.py). In dry-run mode it only reports the count — nothing is
// written to the database. Either way it accumulates a run-wide status tally
// and logs a per-batch breakdown so a run is legible as it progresses.
func (r *Runner) flushSeenLinks(ctx context.Context, rows [][2]string) {
	if len(rows) == 0 {
		return
	}
	breakdown := r.tallyStatuses(rows)
	if r.dryRun {
		r.logger.Printf("DRY-RUN would flush %d seen_links statuses [%s]", len(rows), breakdown)
		return
	}
	sls := make([]store.SeenLink, len(rows))
	for i := range rows {
		sls[i] = store.SeenLink{URL: rows[i][0], Source: "phase4", Status: rows[i][1]}
	}
	if _, err := store.SaveSeenLinksBulk(ctx, r.pool, sls); err != nil {
		r.logger.Printf("seen_links flush error: %v", err)
		return
	}
	r.logger.Printf("flushed %d seen_links statuses [%s]", len(rows), breakdown)
	r.heartbeat(ctx)
}

// tallyStatuses counts buffered rows by status, accumulates the run-wide
// totals, and returns the non-zero ones in a stable, human-readable
// "extracted=12 not_conference=30" form.
func (r *Runner) tallyStatuses(rows [][2]string) string {
	if r.statusTotals == nil {
		r.statusTotals = map[string]int{}
	}
	counts := map[string]int{}
	for _, row := range rows {
		counts[row[1]]++
		r.statusTotals[row[1]]++
	}
	order := []string{"extracted", "not_conference", "low_confidence", "failed_transient", "processing"}
	parts := make([]string, 0, len(counts))
	for _, status := range order {
		if c := counts[status]; c > 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", status, c))
		}
	}
	if len(parts) == 0 {
		return "empty"
	}
	return strings.Join(parts, " ")
}
