// Homepage scan: transport memory, link classification, failure tracking.
package discovery

import (
	"context"
	"net/url"
	"strings"

	"confnotifier/internal/store"
)

// scanHomepages loads every regular domain, classifies its anchors, and keeps
// the learned per-domain state. Returns the new candidate URLs and the set of
// canonical URLs already seen here (for dedup against special sources).
func (d *Discoverer) scanHomepages(ctx context.Context, domains []string) ([]string, map[string]struct{}) {
	known := map[string]struct{}{}
	var out []string

	loader := &homepageLoader{
		http:       NewHTTPFetcher(),
		browser:    d.browser,
		strategies: d.loadStrategies(ctx),
		log:        d.log,
	}
	stateStore := NewStateStore(d.pool)
	states := stateStore.LoadAll(ctx)
	snap := snapshot(states)
	counts := map[string]int{}
	texts := map[string]string{}

	for _, base := range domains {
		// Honour cancellation between domains. A run that outlived its budget
		// (Actions job timeout, cancelled workflow, --dry-run interrupt) must
		// stop here rather than keep scanning every remaining homepage; each
		// domain can cost up to the browser budget on its own.
		if err := ctx.Err(); err != nil {
			d.log.Printf("homepage: discovery cancelled after %d domain(s): %v",
				len(out), err)
			break
		}
		domain := hostOf(base)
		if domain == "" {
			continue
		}
		body, usedURL, tier := loader.Load(ctx, domain)
		st := states[domain]
		if st == nil {
			st = &SourceState{Name: domain}
			states[domain] = st
		}
		if body == "" {
			// A homepage that stops loading must be as visible as a drifted
			// conference site, so it accrues consecutive failures too.
			st.ConsecutiveFail++
			d.log.Printf("homepage: could not load %s, skipping (unreachable %d run(s))",
				domain, st.ConsecutiveFail)
			d.saveStrategy(ctx, domain, "failed", "https://www."+domain)
			continue
		}
		st.ConsecutiveFail = 0
		anchors, matched := classifyAnchors(body, usedURL)
		counts[domain] = matched
		// Keep the page text so the change detector can ask the model why a
		// domain that used to yield links now yields none.
		texts[domain] = stripHTML(body)
		for _, a := range anchors {
			out = append(out, a.URL)
			known[canonical(a.URL)] = struct{}{}
			d.log.Printf("candidate (%s): %s", a.Reason, a.URL)
		}
		if prev := loader.strategies[domain]; prev.Strategy != tier || prev.LoadedURL != usedURL {
			d.log.Printf("%s: loaded via %s (%s)", domain, tier, usedURL)
			d.saveStrategy(ctx, domain, tier, usedURL)
		}
	}

	if changed := changedStates(states, snap); len(changed) > 0 && !d.dryRun {
		if _, err := stateStore.SaveAll(ctx, changed); err != nil {
			d.log.Printf("homepage: save source state: %v", err)
		}
	}
	flagged := d.recordHomepageCounts(ctx, counts)
	d.triageHomepageChanges(ctx, flagged, texts)
	return out, known
}

// loadStrategies returns the remembered transport per domain, empty on error so
// discovery still runs (just without the shortcut).
func (d *Discoverer) loadStrategies(ctx context.Context) map[string]store.DomainStrategy {
	out := map[string]store.DomainStrategy{}
	if d.pool == nil {
		return out
	}
	m, err := store.LoadDomainStrategies(ctx, d.pool)
	if err != nil {
		d.log.Printf("homepage: load strategies: %v", err)
		return out
	}
	return m
}

// saveStrategy remembers which transport and URL worked (best effort).
func (d *Discoverer) saveStrategy(ctx context.Context, domain, tier, url string) {
	if d.dryRun || d.pool == nil {
		return
	}
	if err := store.SaveDomainStrategy(ctx, d.pool, domain, tier, url); err != nil {
		d.log.Printf("homepage: save strategy %s: %v", domain, err)
	}
}

// hostOf reduces a source base URL to the bare hostname used as the strategy
// and change-detector key.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}
