// Homepage scan: transport memory, link classification, failure tracking.
package discovery

import (
	"context"
	"net/url"
	"strings"
	"time"

	"confnotifier/internal/conf"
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
		archive:    NewArchiveFetcher(),
		strategies: d.loadStrategies(ctx),
		log:        d.log,
	}
	stateStore := NewStateStore(d.pool)
	states := stateStore.LoadAll(ctx)
	snap := snapshot(states)
	counts := map[string]int{}
	texts := map[string]string{}

	visited := d.visitedLinks(ctx)
	logged := map[string]bool{}
	resting := 0
	var scan []string
	for _, base := range domains {
		domain := hostOf(base)
		if domain == "" {
			continue
		}
		if restingHomepage(states[domain], nowTime()) {
			resting++
			continue
		}
		scan = append(scan, domain)
	}
	pages := loadHomepages(ctx, loader, scan)
	for i, domain := range scan {
		// Honour cancellation between domains. A run that outlived its budget
		// (Actions job timeout, cancelled workflow, --dry-run interrupt) must
		// stop here rather than keep scanning every remaining homepage; each
		// domain can cost up to the browser budget on its own.
		if err := ctx.Err(); err != nil {
			d.log.Printf("homepage: discovery cancelled after %d domain(s): %v", i, err)
			break
		}
		page := <-pages[i]
		body, usedURL, tier := page.body, page.url, page.tier
		st := states[domain]
		if st == nil {
			st = &SourceState{Name: domain}
			states[domain] = st
		}
		if body == "" {
			// A homepage that stops loading must be as visible as a drifted
			// conference site, so it accrues consecutive failures too.
			st.ConsecutiveFail++
			d.log.Printf("homepage: could not load %s, skipping (unreachable %d run(s)): %v",
				domain, st.ConsecutiveFail, page.err)
			d.saveStrategy(ctx, domain, "failed", "https://www."+domain)
			continue
		}
		anchors, matched := classifyAnchors(body, usedURL)
		if tier == tierArchive {
			// The live site still fails, and an old copy says nothing about
			// today's link count.
			st.ConsecutiveFail++
		} else {
			st.ConsecutiveFail = 0
			counts[domain] = matched
			// Keep the page text so the change detector can ask the model why a
			// domain that used to yield links now yields none.
			texts[domain] = stripHTML(body)
		}
		for _, a := range anchors {
			out = append(out, a.URL)
			known[canonical(a.URL)] = struct{}{}
			// Log each link once, and only if it was never visited.
			if key := conf.CanonicalURL(a.URL); !visited[key] && !logged[key] {
				logged[key] = true
				d.log.Printf("new link (%s): %s", a.Reason, a.URL)
			}
		}
		if prev := loader.strategies[domain]; prev.Strategy != tier || prev.LoadedURL != usedURL {
			d.log.Printf("%s: loaded via %s (%s)", domain, tier, usedURL)
			d.saveStrategy(ctx, domain, tier, usedURL)
		}
	}

	d.log.Printf("homepage: scanned %d site(s), %d conference link(s), %d never visited", len(scan), len(known), len(logged))
	if resting > 0 {
		d.log.Printf("homepage: %d site(s) that keep failing are tried once a day, not this run", resting)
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

const (
	// failuresBeforeRest is how many runs in a row a homepage may fail before it
	// is tried only once a day. Each attempt costs 40s or more.
	failuresBeforeRest = 3
	// restInterval is a little under a day, so a run that starts early still
	// makes the daily attempt.
	restInterval = 20 * time.Hour
)

// restingHomepage reports whether a homepage keeps failing and was already tried
// today. One success clears the streak and it is scanned every run again.
func restingHomepage(st *SourceState, now time.Time) bool {
	return st != nil && st.ConsecutiveFail >= failuresBeforeRest && now.Sub(st.UpdatedAt) < restInterval
}

// homepageWorkers is how many homepages load at once. Loading is nearly all
// waiting on slow sites; the shared Chrome gets at most this many tabs.
const homepageWorkers = 6

// homepage is one loaded page, or the reason it did not load.
type homepage struct {
	body, url, tier string
	err             error
}

// loadHomepages loads every domain with a few workers. Channel i yields domain
// i, so the caller handles results in order while the rest still load.
func loadHomepages(ctx context.Context, loader *homepageLoader, domains []string) []chan homepage {
	pages := make([]chan homepage, len(domains))
	for i := range pages {
		pages[i] = make(chan homepage, 1)
	}
	next := make(chan int)
	go func() {
		defer close(next)
		for i := range domains {
			next <- i
		}
	}()
	for range min(homepageWorkers, len(domains)) {
		go func() {
			for i := range next {
				var p homepage
				if p.err = ctx.Err(); p.err == nil {
					p.body, p.url, p.tier, p.err = loader.Load(ctx, domains[i])
				}
				pages[i] <- p
			}
		}()
	}
	return pages
}

// visitedLinks returns the links already decided, empty on error: it only keeps
// the log short, the pipeline does the real check.
func (d *Discoverer) visitedLinks(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	if d.pool == nil {
		return out
	}
	urls, err := store.LoadTerminalURLs(ctx, d.pool)
	if err != nil {
		d.log.Printf("homepage: load visited links: %v", err)
	}
	for _, u := range urls {
		out[conf.CanonicalURL(u)] = true
	}
	return out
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
