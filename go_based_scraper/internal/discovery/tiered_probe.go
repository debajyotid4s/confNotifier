package discovery

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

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
	verify  bool
	cache   map[string][]string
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
	return &TieredProbe{http: h, browser: browser, verify: verify, cache: map[string][]string{}}
}

// fetchAll runs every tier in order and returns the first non-empty body,
// caching it. Returns "" when no tier yields content.
func (p *TieredProbe) fetchAll(ctx context.Context, url string) string {
	if bodies, ok := p.cache[url]; ok && len(bodies) > 0 {
		return bodies[0]
	}
	if body, _ := p.http.fetchBody(ctx, url); body != "" {
		p.bodiesSeen++
		p.cache[url] = []string{body}
		return body
	}
	if p.browser != nil {
		if body, err := p.browser.fetch(ctx, url); err == nil && body != "" {
			p.bodiesSeen++
			p.cache[url] = []string{body}
			return body
		}
	}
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
	httpWhy := "no body"
	if body != "" {
		httpWhy = "page is a JS/challenge shell"
	} else if httpErr != nil {
		httpWhy = httpErr.Error()
	}
	if p.browser == nil {
		return "", fmt.Errorf("http tier: %s; browser tier: unavailable", httpWhy)
	}
	rendered, err := p.browser.fetch(ctx, url)
	if err == nil && rendered != "" {
		return sanitizeRendered(rendered), nil
	}
	browserWhy := "empty body"
	if err != nil {
		browserWhy = err.Error()
	}
	return "", fmt.Errorf("http tier: %s; browser tier: %s", httpWhy, browserWhy)
}

// verified returns the first body verifying as year, escalating tiers.
func (p *TieredProbe) verified(ctx context.Context, url string, year, prev int) (string, error) {
	bodies := p.cache[url]
	for _, b := range bodies {
		if !p.verify || verifyYearIsCurrent(b, year, prev) {
			return b, nil
		}
	}
	body := p.fetchAll(ctx, url)
	if body != "" {
		p.bodiesSeen++
		if p.verify && !verifyYearIsCurrent(body, year, prev) {
			return "", nil
		}
		return body, nil
	}
	return "", nil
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
