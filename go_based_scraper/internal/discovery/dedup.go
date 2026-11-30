package discovery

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
