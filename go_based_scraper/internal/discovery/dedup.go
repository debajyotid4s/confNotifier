package discovery

import (
	"sort"
	"strings"
)

// Discovery accumulates candidates for one run and dedups them against
// seen_links. Handlers claim URLs; the caller persists everything in one
// batch. Mirrors scraper/sources/special/discovery.py.
type Discovery struct {
	seen       map[string]struct{}
	candidates []string
	rows       [][2]string
}

// NewDiscovery builds a Discovery deduped against already-seen URLs.
func NewDiscovery(seen []string) *Discovery {
	m := make(map[string]struct{}, len(seen))
	for _, u := range seen {
		m[canonical(u)] = struct{}{}
	}
	return &Discovery{seen: m}
}

// isNew reports whether a URL (canonically) hasn't been claimed this run.
func (d *Discovery) isNew(url string) bool {
	_, ok := d.seen[canonical(url)]
	return !ok
}

// claim records a newly discovered URL, ignoring duplicates.
func (d *Discovery) claim(url string) {
	key := canonical(url)
	if _, ok := d.seen[key]; ok {
		return
	}
	d.seen[key] = struct{}{}
	d.candidates = append(d.candidates, url)
	d.rows = append(d.rows, [2]string{url, "special"})
}

// Len returns the number of new candidates claimed.
func (d *Discovery) Len() int { return len(d.candidates) }

// Rows returns the (url, source) pairs for bulk persistence.
func (d *Discovery) Rows() [][2]string { return d.rows }

// dedupSort returns a sorted, de-duplicated, canonical URL list.
func dedupSort(in []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, u := range in {
		c := canonical(u)
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

// CanonicalURL folds a URL to the run-wide dedup key (scheme/`www.`/trailing
// slash/query-insensitive). Exported so the pipeline can guarantee a URL is
// never extracted twice in one run even if a source produces duplicates.
func CanonicalURL(u string) string { return canonical(u) }

// canonical folds a URL to a dedup key (scheme/host/path, no www, no trailing
// slash, no tracking params).
func canonical(u string) string {
	lower := strings.ToLower(strings.TrimSpace(u))
	lower = strings.TrimPrefix(lower, "http://")
	lower = strings.TrimPrefix(lower, "https://")
	// drop query string and fragment
	if i := strings.Index(lower, "?"); i >= 0 {
		lower = lower[:i]
	}
	if i := strings.Index(lower, "#"); i >= 0 {
		lower = lower[:i]
	}
	parts := strings.SplitN(lower, "/", 2)
	host := strings.TrimPrefix(parts[0], "www.")
	path := ""
	if len(parts) == 2 {
		path = "/" + parts[1]
	}
	path = strings.TrimRight(path, "/")
	return "https://" + host + path
}
