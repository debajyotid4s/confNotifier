package discovery

import (
	"context"

	"confnotifier/internal/store"
)

// runSpecial runs every special source with learned state, persists new claims,
// and returns them plus their (url, source) rows.
func (d *Discoverer) runSpecial(ctx context.Context, sources []Source) ([]string, [][2]string) {
	stateStore := NewStateStore(d.pool)
	states := stateStore.LoadAll(ctx)
	snap := snapshot(states)

	var allCands []string
	var allRows [][2]string
	seen := map[string]struct{}{}

	for _, s := range specialSources(sources) {
		// Same cancellation rule as the homepage scan: stop between sources
		// rather than spending the remaining budget on probes.
		if err := ctx.Err(); err != nil {
			d.log.Printf("discovery: special sources cancelled after %d source(s): %v",
				len(allCands), err)
			break
		}
		name := sourceKey(s)
		state := states[name]
		if state == nil {
			state = &SourceState{Name: name}
		}
		disc := NewDiscovery(nil)
		probe := NewTieredProbe(NewHTTPFetcher(), d.browser, s.VerifyYear)
		var confirmed bool
		switch s.Type {
		case "path_probe":
			confirmed, _ = handlePathProbe(ctx, s, disc, state, probe)
		case "subdomain_probe":
			confirmed = handleSubdomainProbe(ctx, s, disc, state, probe)
		default:
			continue
		}

		// Seed likely-CFP subdomains for prioritised universities so future
		// editions on those hostnames are probed before link-discovery sees
		// them. Idempotent and applied every run.
		if s.Type == "subdomain_probe" {
			seedSubdomainPrefixes(&s)
		}

		if confirmed {
			state.ConsecutiveFail = 0
		} else {
			state.ConsecutiveFail++
		}

		if disc.Len() > 0 {
			allCands = append(allCands, disc.candidates...)
			allRows = append(allRows, disc.rows...)
			for _, c := range disc.candidates {
				seen[canonical(c)] = struct{}{}
			}
		}
		states[name] = state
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
