package discovery

import (
	"context"
	"log"

	"confnotifier/internal/chdetect"
	"confnotifier/internal/store"
)

// Discoverer runs one discovery pass and returns new candidate URLs.
type Discoverer struct {
	pool    *store.Pool
	log     *log.Logger
	browser *BrowserFetcher
	crt     *Client
	dryRun  bool // when true, discovery fetches and classifies but writes nothing

	// Optional LLM triage for flagged homepages (see triage.go). Both nil by
	// default, so discovery without an LLM key still records and flags.
	triager chdetect.Triager
	sender  chdetect.Sender
}

// SetDryRun toggles read-only discovery: discovery still runs (fetch + classify
// + return candidates) but persists no seen_links rows, so a scrape dry run
// touches no database rows at all.
func (d *Discoverer) SetDryRun(v bool) { d.dryRun = v }

// New builds a Discoverer. A headless-Chrome fetcher is created up front and
// shared by every tier-3 lookup; it degrades to nil-safe no-ops when no
// browser binary is installed. The crt.sh client is created up front too; it
// degrades to a no-op when it cannot reach the cert-transparency log.
func New(p *store.Pool, logger *log.Logger) *Discoverer {
	if logger == nil {
		logger = log.Default()
	}
	return &Discoverer{
		pool:    p,
		log:     logger,
		browser: NewBrowserFetcher(""),
		crt:     NewClient(defaultQueries),
	}
}

// WithCrtClient overrides the crt.sh discovery client (used by tests to point
// at a mock cert-transparency log).
func (d *Discoverer) WithCrtClient(c *Client) *Discoverer {
	d.crt = c
	return d
}

// Run discovers candidates from homepage scanning and special sources, merges
// pending/retryable URLs from previous runs, and persists new claims.
//
// It returns the deduplicated candidate list and the retryable URLs. Each
// discovery source degrades independently: a failed runner logs and continues,
// never aborting the run.
func (d *Discoverer) Run(ctx context.Context) ([]string, []string) {
	sources := LoadSources("")
	regular := RegularDomains(sources)
	special := []Source{}
	for _, s := range sources {
		if s.Type == "regular" || s.Type == "" {
			continue
		}
		special = append(special, s)
	}

	var candidates []string

	// Homepage scanning: every regular homepage, anchored through classify_link.
	if len(regular) > 0 {
		newCands, known := d.scanHomepages(ctx, regular)
		candidates = append(candidates, newCands...)
		_ = known
	}

	// Special sources: path_probe / subdomain_probe.
	if len(special) > 0 {
		newCands, newRows := d.runSpecial(ctx, special)
		candidates = append(candidates, newCands...)
		if len(newRows) > 0 && !d.dryRun {
			if _, err := store.SaveSeenLinksBulk(ctx, d.pool, toSeenLinks(newRows)); err != nil {
				d.log.Printf("discovery: persist special claims: %v", err)
			}
		} else if len(newRows) > 0 {
			d.log.Printf("discovery: skipping persist of %d special claim(s) [dry-run]", len(newRows))
		}
	}

	// Certificate-transparency sweep: queue any .ac.bd / .edu.bd host we have
	// never seen (often a fresh conference subdomain) as a pending candidate.
	// This is the one net that catches a subdomain link-discovery has never
	// observed, so it runs independent of the others and fails open.
	if d.crt != nil {
		if n, err := Discover(ctx, d.pool, d.crt, d.dryRun, nowTime()); err != nil {
			d.log.Printf("discovery: crt.sh sweep: %v", err)
		} else if n > 0 {
			d.log.Printf("discovery: crt.sh queued %d new candidate(s)", n)
		}
	}

	// Merge pending + retryable URLs from earlier runs.
	pending, err := store.LoadPendingURLs(ctx, d.pool)
	if err != nil {
		d.log.Printf("discovery: load pending: %v", err)
	}
	retryable, err := store.LoadRetryableURLs(ctx, d.pool)
	if err != nil {
		d.log.Printf("discovery: load retryable: %v", err)
	}
	retryURLs := make([]string, 0, len(retryable))
	for _, sl := range retryable {
		retryURLs = append(retryURLs, sl.URL)
	}

	all := append(candidates, pending...)
	unique := dedupSort(all)
	return unique, retryURLs
}
