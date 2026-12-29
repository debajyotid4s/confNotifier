package discovery

import (
	"sort"
	"strings"

	"confnotifier/internal/conf"
)

// Discovery accumulates candidates for one run and dedups them against
// seen_links. Handlers claim URLs; the caller persists everything in one
// batch. Mirrors scraper/sources/special/discovery.py.
type Discovery struct {
	seen       map[string]struct{}
	visited    map[string]int // canonical URL -> latest edition year already covered
	candidates []string
	rows       [][2]string
	live       []string // editions seen live this run, for the log
}

// NewDiscovery builds a Discovery deduped against already-seen URLs.
func NewDiscovery(seen []string) *Discovery {
	m := make(map[string]struct{}, len(seen))
	for _, u := range seen {
		m[canonical(u)] = struct{}{}
	}
	return &Discovery{seen: m}
}

// NewDiscoveryVisited builds a Discovery that knows which URLs earlier runs
// already decided, and the latest edition year each visit covers.
func NewDiscoveryVisited(visited map[string]int) *Discovery {
	d := &Discovery{seen: make(map[string]struct{}, len(visited)), visited: make(map[string]int, len(visited))}
	for u, year := range visited {
		key := canonical(u)
		d.seen[key] = struct{}{}
		d.visited[key] = max(d.visited[key], year)
	}
	return d
}

// claimEdition records the page of one edition.
//
// An address naming its year (/2027/, icps2027.sust.edu) is its own key. One
// that does not (qpain.org) serves every edition in turn, so it is claimed as
// link + year: a visit for 2026 closes 2026 only, and 2027 opens once as new.
func (d *Discovery) claimEdition(url string, year int) {
	if d.isNewEdition(url, year) {
		d.live = append(d.live, itoa(year)+" is new")
		d.claim(editionKey(url, year))
	} else {
		d.live = append(d.live, itoa(year)+" already tracked")
	}
}

// isNewEdition reports whether this edition of the page was never visited.
func (d *Discovery) isNewEdition(url string, year int) bool {
	key := editionKey(url, year)
	// A visit recorded without a year covers the editions up to its own year,
	// so nothing already tracked is opened again.
	if visitedYear, ok := d.visited[canonical(url)]; ok && key != url && year <= visitedYear {
		return false
	}
	return d.isNew(key)
}

// editionKey is the URL itself when its dedup key names the year, else link +
// year. (The dedup key drops the query, so index.php?year=2027 needs the tag.)
func editionKey(url string, year int) string {
	if strings.Contains(canonical(url), itoa(year)) {
		return url
	}
	return conf.RootYearTag(url, year)
}

// isNew reports whether a URL (canonically) was neither decided in an earlier
// run nor claimed in this one.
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
