// Homepage loading: remembered transport, www variants, browser escalation.
package discovery

import (
	"context"
	"log"
	"strings"
	"time"

	"confnotifier/internal/store"
)

// Tier names match the Python strategy table so a domain switched between the
// two implementations keeps its remembered transport.
const (
	tierRequests = "requests"
	tierBrowser  = "playwright"
)

// homepageBrowserBudget bounds the browser attempt for one homepage. A
// Cloudflare challenge can hold a page for 45s; across 70+ domains that would
// dominate the run, and a homepage that needs more than this is not worth it.
const homepageBrowserBudget = 20 * time.Second

// homepageLoader fetches one university homepage: plain HTTP first, then
// headless Chrome for JS/challenge shells, on both the www and bare domains.
type homepageLoader struct {
	http       *HTTPFetcher
	browser    *BrowserFetcher
	strategies map[string]store.DomainStrategy
	log        *log.Logger
}

// Load returns a usable body, the URL that produced it, and the tier. An empty
// body means no transport could load the page.
func (l *homepageLoader) Load(ctx context.Context, domain string) (body, usedURL, tier string) {
	cached := l.strategies[domain]
	for i, u := range urlVariants(domain, cached.LoadedURL) {
		// A domain that only ever answered to the browser should not spend a
		// request on the transport already known to fail there.
		if i == 0 && cached.Strategy == tierBrowser {
			if b, ok := l.browserBody(ctx, u); ok {
				return b, u, tierBrowser
			}
		}
		if b, err := l.http.fetchBody(ctx, u); err == nil && usableHomepage(b) {
			return b, u, tierRequests
		}
		if b, ok := l.browserBody(ctx, u); ok {
			return b, u, tierBrowser
		}
	}
	return "", "", ""
}

// browserBody renders one URL with a bounded budget, reporting whether the
// result is a real page rather than a challenge shell.
func (l *homepageLoader) browserBody(ctx context.Context, url string) (string, bool) {
	if l.browser == nil || !l.browser.available() {
		return "", false
	}
	bctx, cancel := context.WithTimeout(ctx, homepageBrowserBudget)
	defer cancel()
	body, err := l.browser.fetch(bctx, url)
	if err != nil || !usableHomepage(body) {
		return "", false
	}
	return body, true
}

// usableHomepage rejects empty bodies, Cloudflare interstitials and JS shells
// that carry no links yet.
func usableHomepage(body string) bool {
	return len(strings.TrimSpace(body)) > 50 && !LooksLikeShell(body)
}

// urlVariants lists homepage URLs to try, preferred first: some hosts only
// answer on www, others only on the bare domain.
func urlVariants(domain, preferred string) []string {
	d := strings.TrimSpace(domain)
	d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
	d = strings.TrimSuffix(d, "/")
	candidates := []string{"https://www." + d, "https://" + d}
	if preferred != "" {
		candidates = append([]string{preferred}, candidates...)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(candidates))
	for _, u := range candidates {
		if seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}
