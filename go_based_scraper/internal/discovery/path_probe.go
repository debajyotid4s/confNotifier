package discovery

import (
	"context"
	"strings"
)

// --- path_probe ---

func expandPath(base, pattern string, year int) string {
	if pattern == "" {
		return base
	}
	return base + replaceAll(pattern, "{year}", itoa(year))
}

// handlePathProbe is the path_probe handler. See the Python runner for the
// tiered, learned-pattern-first, state-self-advancing contract.
//
// Returns confirmed (a live edition was verified this run) and drift (a
// long-working pattern suddenly missed — possible URL restructuring).
func handlePathProbe(ctx context.Context, s Source, d *Discovery, state *SourceState, probe *TieredProbe) (confirmed, drift bool) {
	base := trimRight(s.BaseURL, "/")
	if base == "" {
		return false, false
	}
	years := probeYears(s, state.LastConfirmedYear, nowTime())
	if len(years) == 0 {
		return false, false
	}
	interval := cadenceStep(s)
	ordered := orderCandidates(s.Candidates, state.WorkingCandidate)
	if len(ordered) == 0 {
		ordered = []string{""} // no patterns declared: the base page is the edition
	}
	primary := ordered[0]

	// Only what this run saw counts. Trusting the stored year here would stop
	// the search for an edition that was recorded too early.
	confirmedYears := map[int]bool{}
	confirm := func(year int, pattern, url string) {
		confirmed = true
		confirmedYears[year] = true
		if state.LastConfirmedYear == nil || year >= *state.LastConfirmedYear {
			state.LastConfirmedYear = &year
			state.WorkingCandidate = pattern
		}
		d.claimEdition(url, year)
	}

	// Tier 1 — learned (or first) pattern across all years, newest first.
	primaryHitNewest := false
	for _, year := range years {
		url := expandPath(base, primary, year)
		if _, err := probe.verified(ctx, url, year, year-interval); err == nil {
			confirm(year, primary, url)
			primaryHitNewest = (year == years[0])
			break
		}
	}

	// Tier 2 — remaining substantive patterns, unseen URLs only.
	substantive := []string{}
	for _, p := range ordered[1:] {
		if p != "" {
			substantive = append(substantive, p)
		}
	}
	for _, year := range years {
		if confirmedYears[year] {
			continue
		}
		for _, pattern := range substantive {
			url := expandPath(base, pattern, year)
			if !d.isNewEdition(url, year) {
				continue
			}
			if _, err := probe.verified(ctx, url, year, year-interval); err == nil {
				confirm(year, pattern, url)
				break
			}
		}
	}

	// Tier 3 — homepage discovery for unconfirmed years, newest first.
	rescued := false
	if s.DiscoverLinks {
		for _, year := range years {
			if confirmedYears[year] {
				continue
			}
			if hit := discoverYearLinks(ctx, probe, base, year, d, year-interval); hit != "" {
				rescued = true
				confirmed = true
				confirmedYears[year] = true
				if state.LastConfirmedYear == nil || year >= *state.LastConfirmedYear {
					state.LastConfirmedYear = &year
				}
				break
			}
		}
	}

	// Tier 2b — bare base fallback, runs last so it can never shadow discovery.
	if hasEmptyPattern(ordered) && !confirmedYears[years[0]] {
		for _, year := range years {
			if confirmedYears[year] {
				continue
			}
			if _, err := probe.verified(ctx, base, year, year-interval); err == nil {
				confirm(year, "", base)
				break
			}
		}
	}

	if rescued && primary != "" && !primaryHitNewest {
		drift = true
	}
	return confirmed, drift
}

func hasEmptyPattern(candidates []string) bool {
	for _, c := range candidates {
		if c == "" {
			return true
		}
	}
	return false
}

// discoverYearLinks crawls the homepage for any link carrying the target year.
func discoverYearLinks(ctx context.Context, probe *TieredProbe, base string, year int, d *Discovery, prev int) string {
	base = trimRight(base, "/")
	if base == "" {
		return ""
	}
	body, err := probe.raw(ctx, base)
	if err != nil || body == "" {
		return ""
	}
	seen := 0
	for _, href := range extractAnchors(body, base) {
		if !strings.Contains(href, itoa(year)) {
			continue
		}
		if !d.isNew(href) {
			continue
		}
		if seen >= 10 {
			break
		}
		seen++
		// Links get the cheap transport only, which bounds the cost (as Python).
		if b, err := probe.http.fetchBody(ctx, href); err == nil && b != "" &&
			verifyYearIsCurrent(b, year, prev) {
			d.claim(href)
			return href
		}
	}
	return ""
}
