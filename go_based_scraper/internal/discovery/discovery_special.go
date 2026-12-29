package discovery

import (
	"context"
	"strings"
	"sync"
	"time"

	"confnotifier/internal/store"
)

// runSpecial runs every special source with learned state, persists new claims,
// and returns them plus their (url, source) rows.
func (d *Discoverer) runSpecial(ctx context.Context, sources []Source) ([]string, [][2]string) {
	stateStore := NewStateStore(d.pool)
	states := stateStore.LoadAll(ctx)
	snap := snapshot(states)
	visited, err := store.LoadVisitedYears(ctx, d.pool)
	if err != nil {
		// Without it every known link would look new, so skip this step.
		d.log.Printf("discovery: special sources skipped, visited links unavailable: %v", err)
		return nil, nil
	}

	var allCands []string
	var allRows [][2]string
	// The sources are unrelated sites, so a few are probed side by side. Each
	// has its own state, probe and claims; results are merged in config order.
	specials := specialSources(sources)
	found := make([]*Discovery, len(specials))
	var wg sync.WaitGroup
	slots := make(chan struct{}, specialWorkers)
	for i, s := range specials {
		name := sourceKey(s)
		state := states[name]
		if state == nil {
			state = &SourceState{Name: name}
			states[name] = state
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			// Same cancellation rule as the homepage scan: start no source
			// once the run's budget is spent.
			if ctx.Err() == nil {
				found[i] = d.probeSpecial(ctx, s, state, visited)
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		d.log.Printf("discovery: special sources cancelled: %v", err)
	}
	for _, disc := range found {
		if disc != nil {
			allCands = append(allCands, disc.candidates...)
			allRows = append(allRows, disc.rows...)
		}
	}

	changed := changedStates(states, snap)
	if len(changed) > 0 && !d.dryRun {
		if _, err := stateStore.SaveAll(ctx, changed); err != nil {
			d.log.Printf("discovery: save source state: %v", err)
		}
	} else if len(changed) > 0 {
		d.log.Printf("discovery: skipping persist of %d source state row(s) [dry-run]", len(changed))
	}
	return allCands, allRows
}

// specialWorkers is how many special sources are probed at once. They share one
// Chrome, so this also bounds its open tabs.
const specialWorkers = 4

// probeSpecial probes one source, updates its state and returns its claims.
func (d *Discoverer) probeSpecial(ctx context.Context, s Source, state *SourceState, visited map[string]int) *Discovery {
	start := nowTime()
	forgetFutureYear(state, start)
	disc := NewDiscoveryVisited(visited)
	probe := NewTieredProbe(NewHTTPFetcher(), d.browser, s.VerifyYear)
	var confirmed bool
	if s.Type == "path_probe" {
		confirmed, _ = handlePathProbe(ctx, s, disc, state, probe)
	} else {
		confirmed = handleSubdomainProbe(ctx, s, disc, state, probe)
		// Seed likely-CFP subdomains for prioritised universities so future
		// editions on those hostnames are probed before link-discovery sees
		// them. Idempotent and applied every run.
		seedSubdomainPrefixes(&s)
	}
	if confirmed {
		state.ConsecutiveFail = 0
	} else {
		state.ConsecutiveFail++
	}
	found := strings.Join(disc.live, ", ")
	if found == "" {
		found = "no edition confirmed"
	}
	d.log.Printf("special: %s: %s, %d link(s) claimed (%.0fs)", sourceKey(s), found, disc.Len(), nowTime().Sub(start).Seconds())
	return disc
}

// forgetFutureYear clears a confirmed year that lies ahead of now. A future
// edition must be seen again each run; the handler records it back if the site
// really shows it. This also undoes years recorded without a check.
func forgetFutureYear(state *SourceState, now time.Time) {
	if state.LastConfirmedYear != nil && *state.LastConfirmedYear > now.Year() {
		state.LastConfirmedYear = nil
	}
}

// specialSources filters to non-regular special sources.
func specialSources(sources []Source) []Source {
	out := []Source{}
	for _, s := range sources {
		if s.Type == "path_probe" || s.Type == "subdomain_probe" {
			out = append(out, s)
		}
	}
	return out
}

// sourceKey returns the stable per-source key.
func sourceKey(s Source) string {
	if s.Name != "" {
		return s.Name
	}
	if s.BaseURL != "" {
		return s.BaseURL
	}
	if s.BaseDomain != "" {
		return s.BaseDomain
	}
	return s.Type
}

func toSeenLinks(rows [][2]string) []store.SeenLink {
	out := make([]store.SeenLink, 0, len(rows))
	for _, r := range rows {
		out = append(out, store.SeenLink{URL: r[0], Source: "special", Status: "pending"})
	}
	return out
}
