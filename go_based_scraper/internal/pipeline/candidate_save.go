// Candidate processing tail: extraction, dry-run reporting, save and
// notification. Split out of candidate.go so each file stays small.
package pipeline

import (
	"context"
	"time"

	"confnotifier/internal/conf"
)

// maxDryRunChars mirrors the extractor's page-text budget, so the dry-run log
// reports the same size the model would have received.
const maxDryRunChars = 14000

// dryRunCandidate fetches a page and reports what would go to the model without
// spending any LLM quota.
func (cp *CandidateProcessor) dryRunCandidate(ctx context.Context, url string) (string, Outcome) {
	text, err := cp.extract.Extract(ctx, url)
	if err != nil {
		cp.logger.Printf("DRY-RUN fetch failed for %s: %v", url, err)
		return url, FailedExtraction
	}
	focused := conf.FocusText(text, maxDryRunChars, 0)
	cp.stats.Bump("would_extract")
	cp.logger.Printf("DRY-RUN would send %d char(s) to the model: %s", len(focused), url)
	return url, WouldExtract
}

func (cp *CandidateProcessor) doExtract(ctx context.Context, url string) (map[string]any, error) {
	cp.stats.MarkExtraction()
	text, err := cp.extract.Extract(ctx, url)
	if err != nil {
		return nil, err
	}
	return cp.extract.ExtractConferences(ctx, text, url, nil, cp.now(), cp.client)
}

func (cp *CandidateProcessor) saveAndNotify(ctx context.Context, url string, result map[string]any, existingID int) (string, Outcome) {
	if cp.dryRun {
		cp.stats.Bump("inserted")
		cp.logger.Printf("DRY-RUN would save conference: %s", asString(result["title"]))
		return url, Saved
	}
	result["raw_source"] = url
	res, err := cp.store.SaveConference(ctx, result, existingID)
	if err != nil || !res.Success {
		cp.logger.Printf("Conference save failed for %s — will retry next run", url)
		return url, FailedSave
	}
	if res.ConfID != 0 {
		cp.index.Add(res.ConfID, asString(result["website"]), asString(result["title"]),
			asString(result["date_start"]), deadlineValues(conf.ExtractedDeadlines(result)))
	}
	if existingID != 0 {
		cp.logger.Printf("Merged duplicate edition into conference %d", existingID)
		cp.stats.Bump("merged")
		return url, DuplicateEdition
	}
	if !res.WasInserted {
		cp.logger.Printf("Conference already in DB (deadlines refreshed): %s", asString(result["title"]))
		cp.stats.Bump("updated")
		return url, Updated
	}
	cp.stats.Bump("inserted")
	cp.logger.Printf("New conference saved: %s", asString(result["title"]))
	if !conf.HasUsableContent(result) {
		cp.stats.Bump("tba")
		cp.logger.Printf("TBA conference (no dates yet): %s", asString(result["title"]))
	}
	if res.ConfID != 0 && hasDeadlineWithinDays(result, notifyWindowDays, cp.now()) {
		if ok, err := cp.notifier.Notify(ctx, result); ok && err == nil {
			_ = cp.store.MarkNotified(ctx, res.ConfID)
			cp.stats.Bump("notifications")
		}
	} else {
		cp.logger.Printf("No deadline within %d days — saved but not announced", notifyWindowDays)
	}
	return url, Saved
}

func (cp *CandidateProcessor) storedDeadlines(ctx context.Context, website string) map[string]any {
	stored, err := cp.store.StoredSubmissionDeadlines(ctx, website)
	if err != nil {
		cp.logger.Printf("stored deadlines error for %s: %v", website, err)
	}
	return stored
}

// hasDeadlineWithinDays reports whether any deadline falls in [now, now+days].
func hasDeadlineWithinDays(result map[string]any, days int, now time.Time) bool {
	for _, typ := range conf.SubmissionTypes {
		d := conf.CoerceDate(result[typ+"_deadline"])
		if d.IsZero() {
			continue
		}
		ds := d.Sub(now).Hours() / 24
		if ds >= 0 && ds <= float64(days) {
			return true
		}
	}
	return false
}
