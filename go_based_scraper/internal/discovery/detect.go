// Homepage change detection: the deterministic half of scraper/change_detector.
//
// Python records every homepage's conference-link count per run, keeps a median
// baseline, and flags a domain that drops to zero twice in a row. It then asks
// Gemini why the links vanished. The LLM triage is deliberately out of scope
// here; flagging and history are kept, so a redesign is visible in the run log
// instead of looking like an ordinary quiet run.
package discovery

import (
	"context"

	"confnotifier/internal/store"
)

const (
	// domainHistoryLen is how many runs of link counts are kept per domain.
	domainHistoryLen = 5
	// domainMinHistoryRuns is how many positive runs are needed before a
	// median baseline is trusted.
	domainMinHistoryRuns = 3
	// domainZeroRunsToFlag is how many consecutive zero-link runs mean the page
	// changed rather than being between editions.
	domainZeroRunsToFlag = 2
)

// nextDomainState advances one domain's counters. Pure, so it is unit-testable.
func nextDomainState(history []int, baseline, zeros, found int) (out []int, newBaseline, newZeros int, flagged bool) {
	out = append(append([]int{}, history...), found)
	if len(out) > domainHistoryLen {
		out = out[len(out)-domainHistoryLen:]
	}
	if found > 0 {
		zeros = 0
	} else {
		zeros++
	}
	positive := make([]int, 0, len(out))
	for _, v := range out {
		if v > 0 {
			positive = append(positive, v)
		}
	}
	if len(positive) >= domainMinHistoryRuns {
		baseline = medianInt(positive)
	}
	return out, baseline, zeros, found == 0 && zeros >= domainZeroRunsToFlag && baseline > 0
}

// medianInt returns the middle value of an unordered slice (0 when empty).
func medianInt(values []int) int {
	if len(values) == 0 {
		return 0
	}
	ordered := append([]int{}, values...)
	for i := 1; i < len(ordered); i++ {
		for j := i; j > 0 && ordered[j] < ordered[j-1]; j-- {
			ordered[j], ordered[j-1] = ordered[j-1], ordered[j]
		}
	}
	mid := len(ordered) / 2
	if len(ordered)%2 == 1 {
		return ordered[mid]
	}
	return (ordered[mid-1] + ordered[mid]) / 2
}

// recordHomepageCounts persists this run's counts and returns the domains that
// are now flagged (zero links, zero-streak reached, positive baseline).
// Dry-run writes nothing and flags nothing.
func (d *Discoverer) recordHomepageCounts(ctx context.Context, counts map[string]int) map[string]int {
	if d.dryRun || d.pool == nil || len(counts) == 0 {
		return nil
	}
	domains := make([]string, 0, len(counts))
	for domain := range counts {
		domains = append(domains, domain)
	}
	existing, err := store.LoadDomainStats(ctx, d.pool, domains)
	if err != nil {
		d.log.Printf("change_detector: load domain stats: %v", err)
		return nil
	}
	flagged := map[string]int{}
	stats := make([]store.DomainStat, 0, len(domains))
	for _, domain := range domains {
		st := existing[domain]
		history, baseline, zeros, isFlagged := nextDomainState(
			st.History, st.Baseline, st.ConsecutiveZero, counts[domain])
		stats = append(stats, store.DomainStat{
			Domain: domain, LinksFound: counts[domain], History: history,
			Baseline: baseline, ConsecutiveZero: zeros,
		})
		if isFlagged {
			flagged[domain] = baseline
			d.log.Printf("change_detector: %s flagged — %d consecutive zero-link run(s), "+
				"baseline %d; the page may have been redesigned — check it manually",
				domain, zeros, baseline)
		}
	}
	if err := store.SaveDomainStats(ctx, d.pool, stats); err != nil {
		d.log.Printf("change_detector: save domain stats: %v", err)
	}
	return flagged
}
