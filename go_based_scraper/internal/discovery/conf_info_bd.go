package discovery

import (
	"context"
	"strings"
)

// --- conf_info_bd ---

// handleConfInfoBD scrapes the aggregator table and claims each conf-link.
func handleConfInfoBD(ctx context.Context, s Source, d *Discovery, probe *TieredProbe) bool {
	url := s.BaseURL
	if url == "" {
		url = "https://conf.info.bd"
	}
	body, err := probe.raw(ctx, url)
	if err != nil || body == "" {
		return false
	}
	before := d.Len()
	for _, href := range extractConfLinks(body) {
		if d.isNew(href) {
			d.claim(href)
		}
	}
	return d.Len() > before || before > 0
}

// extractConfLinks pulls conf.info.bd links (a.conf-link anchors).
func extractConfLinks(html string) []string {
	hrefs := linkRe.FindAllStringSubmatch(html, -1)
	out := []string{}
	for _, m := range hrefs {
		if len(m) < 2 {
			continue
		}
		href := strings.TrimSpace(m[1])
		if strings.Contains(href, "conf-link") {
			continue
		}
		if strings.HasPrefix(href, "http") {
			out = append(out, href)
		}
	}
	return out
}
