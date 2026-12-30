// Wiring the LLM triage into the discoverer.
//
// The triager is optional: without one the change detector
// still records history and flags domains (the deterministic half), but spends
// no model calls. Discovery therefore works unchanged in environments without
// an LLM key.
package discovery

import (
	"context"
	"log"
	"time"

	"confnotifier/internal/chdetect"
)

// SetTriager gives the discoverer the means to explain a flagged homepage.
// triager must satisfy chdetect.Triager (extract.Client does).
func (d *Discoverer) SetTriager(triager chdetect.Triager) {
	d.triager = triager
}

// triageHomepageChanges runs the LLM triage for the domains this run flagged.
// It is a no-op without a triager, and never fails the run.
func (d *Discoverer) triageHomepageChanges(ctx context.Context, flagged map[string]int, texts map[string]string) {
	if d.dryRun || d.pool == nil || d.triager == nil || len(flagged) == 0 {
		return
	}
	observed := make(map[string]chdetect.Observed, len(flagged))
	for domain := range flagged {
		observed[domain] = chdetect.Observed{PageText: texts[domain]}
	}
	var logger *log.Logger
	if d.log != nil {
		logger = d.log
	}
	chdetect.Run(ctx, d.pool, flagged, observed, d.triager, time.Now(), logger)
}
