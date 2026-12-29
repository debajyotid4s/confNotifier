package discovery

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// errYearNotShown means no transport produced a page showing the wanted year.
var errYearNotShown = errors.New("no page shows the wanted year")

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// TieredProbe verifies-aware transport escalation plus year verification.
//
// Tries the cheap HTTP tiers (requests, curl-equivalent) first, then the
// headless-Chrome tier, and caches bodies per URL so a year re-check never
// re-spends a request. It escalates tiers while fetched bodies fail
// verification, not just on fetch failure (a 200 carrying a challenge shell is
// a miss, not a page).
type TieredProbe struct {
	http    *HTTPFetcher
	browser *BrowserFetcher
	archive *ArchiveFetcher // optional, for extraction only
	verify  bool
	cache   map[string][]string
	closed  map[string]bool // hosts that refused or never answered this run
	// bodiesSeen counts fetched bodies; >0 distinguishes "unreachable" from
	// "reachable but wrong edition".
	bodiesSeen int
}

// NewTieredProbe builds a probe. verify=false skips year checks. A non-nil
// browser is appended as the final escalation tier.
func NewTieredProbe(h *HTTPFetcher, browser *BrowserFetcher, verify bool) *TieredProbe {
	if h == nil {
		h = NewHTTPFetcher()
	}
	return &TieredProbe{http: h, browser: browser, verify: verify, cache: map[string][]string{}, closed: map[string]bool{}}
}

// WithArchive lets extraction read the public archive copy of a page whose site
// refuses us.
func (p *TieredProbe) WithArchive(a *ArchiveFetcher) *TieredProbe {
	p.archive = a
	return p
}

// WithoutArchive returns a probe over the same tiers that reads live pages only.
func (p *TieredProbe) WithoutArchive() *TieredProbe {
	return NewTieredProbe(p.http, p.browser, p.verify)
}

// fetchAll runs every tier in order and returns the first non-empty body,
// caching it. Returns "" when no tier yields content.
func (p *TieredProbe) fetchAll(ctx context.Context, url string) string {
	if bodies, ok := p.cache[url]; ok && len(bodies) > 0 {
		return bodies[0]
	}
	// A host that is closed to us is closed on every address: asking for each
	// one costs a minute or more.
	if p.closed[hostOf(url)] {
		return ""
	}
	body, err := p.http.fetchBody(ctx, url)
	if body != "" {
		p.bodiesSeen++
		p.cache[url] = []string{body}
		return body
	}
	unreachable := hostUnreachable(err)
	if p.browser != nil && !pageNotFound(err) && !unreachable {
		if body, err := p.browser.fetch(ctx, url); err == nil && body != "" {
			p.bodiesSeen++
			p.cache[url] = []string{body}
			return body
		}
	}
	if ctx.Err() == nil && (unreachable || refused(err)) {
		p.closed[hostOf(url)] = true
	}
	// Remember the miss too: each year asks for the same address again.
	p.cache[url] = []string{""}
	return ""
}

// raw returns the best body across tiers for a URL, cached.
func (p *TieredProbe) raw(ctx context.Context, url string) (string, error) {
	return p.fetchAll(ctx, url), nil
}

// Raw returns the best rendered body across all tiers for a URL (HTTP then
// Chrome), or "" when no tier yields content. Exported so the extraction path
// can reuse the same transport resilience as discovery.
func (p *TieredProbe) Raw(ctx context.Context, url string) string {
	return p.fetchAll(ctx, url)
}

// FetchForExtraction returns a usable page text, escalating to the headless
// browser when the cheap HTTP body is empty or a JS/challenge shell. HTML is
// reduced to text here: the extractor's prompt expects prose, not markup.
//
// The error names both tiers, so a page that never extracts is diagnosable
// from the pipeline log instead of a generic "no usable body".
func (p *TieredProbe) FetchForExtraction(ctx context.Context, url string) (string, error) {
	body, httpErr := p.http.fetchBody(ctx, url)
	if body != "" && !LooksLikeShell(body) {
		return stripHTML(body), nil
	}
	blocked := refused(httpErr) || isCloudflareChallenge(body)
	httpWhy := "no body"
	if body != "" {
		httpWhy = "page is a JS/challenge shell"
	} else if httpErr != nil {
		httpWhy = httpErr.Error()
	}
	browserWhy := "unavailable"
	if p.browser != nil {
		rendered, err := p.browser.fetch(ctx, url)
		if err == nil && rendered != "" {
			return sanitizeRendered(rendered), nil
		}
		browserWhy = "empty body"
		if err != nil {
			browserWhy = err.Error()
		}
	}
	if blocked && p.archive != nil {
		copied, _, err := p.archive.fetch(ctx, url, archivePageAge)
		if err == nil && !LooksLikeShell(copied) {
			return stripHTML(copied), nil
		}
		if err != nil {
			browserWhy += "; " + err.Error()
		}
	}
	return "", fmt.Errorf("http tier: %s; browser tier: %s", httpWhy, browserWhy)
}

// verified returns the first body that shows year. It errors when none does, so
// a missing page or an older edition never counts as confirmed.
func (p *TieredProbe) verified(ctx context.Context, url string, year, prev int) (string, error) {
	if p.fetchAll(ctx, url) == "" {
		return "", errYearNotShown
	}
	shows := func(body string) bool {
		return body != "" && (!p.verify || verifyYearIsCurrent(body, year, prev) && !titledForOtherYear(body, year))
	}
	for _, body := range p.cache[url] {
		if shows(body) {
			return body, nil
		}
	}
	// A body that is only a JS or challenge shell says nothing about the year,
	// so render the page once before giving up on it.
	if b := p.cache[url]; len(b) == 1 && p.browser != nil && LooksLikeShell(b[0]) {
		rendered, _ := p.browser.fetch(ctx, url)
		p.cache[url] = append(b, rendered)
		if shows(rendered) {
			return rendered, nil
		}
	}
	return "", errYearNotShown
}

var yearRe = regexp.MustCompile(`20\d\d`)

// titledForOtherYear reports whether the title names only other editions. A
// "QPAIN 2026" homepage that merely links to /2027/ is still the 2026 page.
func titledForOtherYear(content string, year int) bool {
	m := titleRe.FindStringSubmatch(content)
	return m != nil && yearRe.MatchString(m[1]) && !strings.Contains(m[1], itoa(year))
}

// verifyYearIsCurrent is stronger than a bare substring check.
//
// A stale page can mention next year's number once, incidentally (a footer
// copyright range, an offhand deadline note). A page genuinely updated for
// that year features it far more prominently. Either signal suffices:
//  1. the year appears in <title> — a title reliably reflects the edition;
//  2. the year outnumbers the previous known year's mentions in the body.
func verifyYearIsCurrent(content string, targetYear, previousYear int) bool {
	if content == "" {
		return false
	}
	titleMatch := titleRe.FindStringSubmatch(content)
	if titleMatch != nil && strings.Contains(titleMatch[1], itoa(targetYear)) {
		return true
	}
	targetStr := itoa(targetYear)
	targetCount := strings.Count(content, targetStr)
	if targetCount == 0 {
		return false
	}
	if previousYear == 0 {
		return true
	}
	return targetCount >= strings.Count(content, itoa(previousYear))
}
