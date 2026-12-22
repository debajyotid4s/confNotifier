// Intentional divergences from the Python scraper.
//
// The golden suite proves Go and Python agree on the pure domain functions.
// Where they deliberately do NOT agree, the difference is asserted here with
// its reason, so it can never drift silently. See docs/divergences.md.
package golden

import (
	"testing"
	"time"

	"confnotifier/internal/conf"
)

// TestDivergenceConferenceRunningToday: Python treats a conference whose start
// date has passed as "past" and drops it, even when it is still running. Go
// only treats a conference as past once its end date has also passed.
//
// Reason: a conference running today is exactly what the app wants to show;
// dropping it loses a live event. Python's rule is the bug (fixed in Go).
func TestDivergenceConferenceRunningToday(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

	running := map[string]any{"date_start": "2026-12-21", "date_end": "2026-12-23"}
	if conf.IsConferenceInPast(running, now) {
		t.Error("a conference running today must not count as past")
	}

	over := map[string]any{"date_start": "2026-12-01", "date_end": "2026-12-05"}
	if !conf.IsConferenceInPast(over, now) {
		t.Error("a conference that ended is past")
	}

	// No end date: the start date alone decides, since nothing says it is
	// still running.
	startOnly := map[string]any{"date_start": "2026-12-01"}
	if !conf.IsConferenceInPast(startOnly, now) {
		t.Error("a past start with no end date is past")
	}
}

// TestDivergenceRootYearMalformed: Python's parse_root_year_tag calls int() on
// the year and raises on garbage, which would abort the run. Go treats a
// malformed legacy tag as an untagged URL and carries on.
//
// Reason: one bad row in seen_links must not kill a scheduled run.
func TestDivergenceRootYearMalformed(t *testing.T) {
	url, year := conf.ParseRootYearTag("root_year:abc:https://example.edu/cfp")
	if year != 0 {
		t.Errorf("malformed year parsed as %d, want 0", year)
	}
	if url != "root_year:abc:https://example.edu/cfp" {
		t.Errorf("malformed tag rewrote the URL to %q", url)
	}
}

// TestDivergenceDeadlineWindowIsExact: the 30-day notify window in Go compares
// exact elapsed time, while Python compares whole calendar days. Go is the more
// precise of the two; the practical difference is at most one day at the edge.
//
// Reason: "deadline within 30 days" means 30*24h, not "30 midnights".
func TestDivergenceDeadlineWindowIsExact(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	within := map[string]any{
		"abstract_deadline": now.Add(29 * 24 * time.Hour).Format(time.RFC3339),
	}
	if !deadlineWithin(within, 30, now) {
		t.Error("a deadline 29 days out must be inside a 30-day window")
	}

	outside := map[string]any{
		"abstract_deadline": now.Add(45 * 24 * time.Hour).Format(time.RFC3339),
	}
	if deadlineWithin(outside, 30, now) {
		t.Error("a deadline 45 days out must be outside a 30-day window")
	}
}
