package discovery

import (
	"context"
	"strings"

	"golang.org/x/net/html"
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

// extractConfLinks pulls the conference-site links out of conf.info.bd's table.
//
// Python selects a.conf-link. When a page carries none of those classes we fall
// back to every absolute link, so a markup change degrades the match instead of
// silently discovering nothing.
func extractConfLinks(body string) []string {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil
	}
	var all, tagged []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			if href, ok := anchorHref(n); ok && strings.HasPrefix(href, "http") {
				all = append(all, href)
				if hasClass(n, "conf-link") {
					tagged = append(tagged, href)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if len(tagged) > 0 {
		return tagged
	}
	return all
}

// hasClass reports whether an element carries a CSS class.
func hasClass(n *html.Node, class string) bool {
	for _, attr := range n.Attr {
		if !strings.EqualFold(attr.Key, "class") {
			continue
		}
		for _, c := range strings.Fields(attr.Val) {
			if c == class {
				return true
			}
		}
	}
	return false
}
