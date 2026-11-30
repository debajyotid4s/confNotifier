package discovery

import (
	"context"
	"fmt"
)

// --- subdomain_probe ---

// handleSubdomainProbe is the subdomain_probe handler. DNS-prefilters each
// prefix+year hostname before any HTTP spend.
func handleSubdomainProbe(ctx context.Context, s Source, d *Discovery, state *SourceState, probe *TieredProbe) (confirmed bool) {
	domain := trimRight(trimRight(s.BaseDomain, "."), ".")
	if domain == "" {
		return false
	}
	years := probeYears(s, state.LastConfirmedYear, nowTime())
	if len(years) == 0 {
		return false
	}
	interval := cadenceStep(s)
	prefixes := []string{}
	for _, p := range s.KnownPrefixes {
		if p = trimAll(p); p != "" {
			prefixes = append(prefixes, p)
		}
	}
	confirmedYears := map[int]bool{}

	confirm := func(year int, url string) {
		confirmedYears[year] = true
		if state.LastConfirmedYear == nil || year >= *state.LastConfirmedYear {
			state.LastConfirmedYear = &year
		}
		if d.isNew(url) {
			d.claim(url)
		}
	}

	live := func(url string, year int) bool {
		if !resolves(url) {
			return false
		}
		_, err := probe.verified(ctx, url, year, year-interval)
		return err == nil
	}

	for _, prefix := range prefixes {
		// Tier 1 — liveness for this prefix, newest first (seen or not).
		for _, year := range years {
			url := fmt.Sprintf("https://%s%d.%s", prefix, year, domain)
			if live(url, year) {
				confirm(year, url)
				break
			}
		}
		// Tier 2 — unseen sweep for this prefix.
		for _, year := range years {
			if confirmedYears[year] {
				continue
			}
			url := fmt.Sprintf("https://%s%d.%s", prefix, year, domain)
			if !d.isNew(url) {
				continue
			}
			if live(url, year) {
				confirm(year, url)
			}
		}
		// Tier 3 — bare host as a last resort.
		bare := fmt.Sprintf("https://%s.%s", prefix, domain)
		if !resolves(bare) {
			continue
		}
		for _, year := range years {
			if confirmedYears[year] {
				continue
			}
			if _, err := probe.verified(ctx, bare, year, year-interval); err == nil {
				confirm(year, bare)
				break
			}
		}
	}
	return len(confirmedYears) > 0
}
