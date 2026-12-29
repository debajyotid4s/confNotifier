// Homepage loading: remembered transport, www variants, browser escalation.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"confnotifier/internal/store"
)

// Tier names match the Python strategy table so a domain switched between the
// two implementations keeps its remembered transport.
const (
	tierRequests = "requests"
	tierBrowser  = "playwright"
	tierArchive  = "archive"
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
	archive    *ArchiveFetcher
	strategies map[string]store.DomainStrategy
	log        *log.Logger
}

// Load returns a usable body, the URL that produced it, and the tier. When no
// transport could load the page the error says why, per URL.
func (l *homepageLoader) Load(ctx context.Context, domain string) (body, usedURL, tier string, err error) {
	cached := l.strategies[domain]
	urls := urlVariants(domain, cached.LoadedURL)
	var why []error
	// A domain that only ever answered to the browser should not spend a
	// request on the transport already known to fail there.
	tried := ""
	if cached.Strategy == tierBrowser {
		tried = urls[0]
		b, err := l.browserBody(ctx, tried)
		if err == nil {
			return b, tried, tierBrowser, nil
		}
		why = append(why, fmt.Errorf("%s: browser: %w", tried, err))
	}
	// Plain HTTP on every address first: often one of www/bare works and the
	// other does not, which is far cheaper to learn without Chrome.
	var render []string
	var status httpStatusError
	statusSeen := false
	for _, u := range urls {
		b, err := l.http.fetchBody(ctx, u)
		if err == nil && usableHomepage(b) {
			return b, u, tierRequests, nil
		}
		if err == nil {
			err = errors.New("JS/challenge page")
		}
		why = append(why, fmt.Errorf("%s: http: %w", u, err))
		// An error status is the site's answer on all its addresses, so Chrome
		// tries only one of those.
		if errors.As(err, &status) {
			if statusSeen {
				continue
			}
			statusSeen = true
		}
		if u != tried && !hostUnreachable(err) {
			render = append(render, u)
		}
	}
	for _, u := range render {
		b, err := l.browserBody(ctx, u)
		if err == nil {
			return b, u, tierBrowser, nil
		}
		why = append(why, fmt.Errorf("%s: browser: %w", u, err))
	}
	// The site is closed to us: read its public archive copy. The reason is
	// still returned, so the caller knows the live site failed.
	home := "https://www." + domain
	copied, taken, err := l.archive.fetch(ctx, home, archiveHomepageAge)
	if err == nil && usableHomepage(copied) {
		l.log.Printf("homepage: %s does not answer us, using its archive copy from %s", domain, taken.Format(time.DateOnly))
		return copied, home, tierArchive, oneLine(why)
	}
	if err == nil {
		err = errors.New("archive: JS/challenge page")
	}
	return "", "", "", oneLine(append(why, err))
}

// hostUnreachable reports a failure below HTTP: no DNS record, or no connection
// at all. Chrome uses the same network, so it would only wait again.
func hostUnreachable(err error) bool {
	var dns *net.DNSError
	var op *net.OpError
	return errors.As(err, &dns) || errors.As(err, &op) && op.Op == "dial"
}

// oneLine joins errors on one log line.
func oneLine(errs []error) error {
	parts := make([]string, len(errs))
	for i, e := range errs {
		parts[i] = strings.ReplaceAll(e.Error(), "\n", " ")
	}
	return errors.New(strings.Join(parts, "; "))
}

// browserBody renders one URL with a bounded budget. A challenge shell is an
// error, not a page.
func (l *homepageLoader) browserBody(ctx context.Context, url string) (string, error) {
	if l.browser == nil || !l.browser.available() {
		return "", errNoBrowser
	}
	bctx, cancel := context.WithTimeout(ctx, homepageBrowserBudget)
	defer cancel()
	body, err := l.browser.fetch(bctx, url)
	if err != nil {
		if bctx.Err() != nil && ctx.Err() == nil {
			return "", fmt.Errorf("no page within %s", homepageBrowserBudget)
		}
		return "", err
	}
	if !usableHomepage(body) {
		return "", errors.New("JS/challenge page")
	}
	return body, nil
}

// usableHomepage rejects empty bodies, Cloudflare interstitials and JS shells
// that carry no links yet.
func usableHomepage(body string) bool {
	return len(strings.TrimSpace(body)) > 50 && !LooksLikeShell(body)
}

// urlVariants lists homepage URLs to try, preferred first: some hosts only
// answer on www, others only on the bare domain, and a few have broken HTTPS.
func urlVariants(domain, preferred string) []string {
	d := strings.TrimSpace(domain)
	d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
	d = strings.TrimSuffix(d, "/")
	candidates := []string{"https://www." + d, "https://" + d, "http://www." + d}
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
