// probe_extractor.go — an Extractor backed by the discovery TieredProbe.
//
// The plain HTTPExtractor does a single GET, which fails on the university
// sites the scraper exists to cover: private/self-signed certs (kuet, mist,
// bsmmu) and Cloudflare-protected pages. The TieredProbe escalates through
// insecure-TLS HTTP tiers and headless Chrome, so extraction uses it to reach
// the same pages discovery does. A site that refuses us is read from its public
// archive copy.
//
// Lives in pipeline (not extract) to avoid an import cycle: extract imports
// pipeline for the Extractor interface, so the adapter must sit above extract.
package pipeline

import (
	"context"
	"fmt"
	"strings"
	"time"

	"confnotifier/internal/discovery"
	"confnotifier/internal/extract"
)

// ProbeExtractor adapts the discovery TieredProbe to the Extractor interface.
type ProbeExtractor struct {
	probe  *discovery.TieredProbe
	client *extract.Client
}

// NewProbeExtractor builds an extractor that fetches through the tiered probe.
// A nil browser lets the probe degrade gracefully when Chrome is absent. The
// client is the same one used for the LLM, so DailyExhausted reflects the true
// remaining budget.
func NewProbeExtractor(browser *discovery.BrowserFetcher, client *extract.Client) *ProbeExtractor {
	if browser == nil {
		browser = discovery.NewBrowserFetcher("")
	}
	return &ProbeExtractor{
		probe:  discovery.NewTieredProbe(discovery.NewHTTPFetcher(), browser, false).WithArchive(discovery.NewArchiveFetcher()),
		client: client,
	}
}

// Extract fetches a URL's page text through the HTTP tiers, escalating to the
// rendered browser tier when the cheap body is empty or a challenge shell.
func (e *ProbeExtractor) Extract(ctx context.Context, url string) (string, error) {
	body, err := e.probe.FetchForExtraction(ctx, url)
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", url, err)
	}
	if strings.TrimSpace(body) == "" {
		return "", fmt.Errorf("fetch %s: empty page text", url)
	}
	return body, nil
}

// ExtractConferences runs the LLM over page text (shared with HTTPExtractor).
func (e *ProbeExtractor) ExtractConferences(ctx context.Context, pageText, sourceURL string, previousDeadlines map[string]any, now time.Time, client *extract.Client) (extract.ExtractResult, error) {
	return extract.ExtractConferences(ctx, pageText, sourceURL, previousDeadlines, now, client)
}

// DailyExhausted reports the shared LLM client's remaining budget. The
// extractor does not call the LLM itself, but the loop uses this to stop
// before spending quota it cannot use.
func (e *ProbeExtractor) DailyExhausted() bool {
	return e.client != nil && e.client.DailyExhausted()
}

// LiveOnly returns an extractor that never reads archive copies. The deadline
// recheck needs today's page: a copy from before an extension would undo it.
func (e *ProbeExtractor) LiveOnly() *ProbeExtractor {
	return &ProbeExtractor{probe: e.probe.WithoutArchive(), client: e.client}
}
