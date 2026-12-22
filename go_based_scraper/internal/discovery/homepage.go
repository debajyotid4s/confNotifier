package discovery

import (
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"confnotifier/internal/conf"
)

// nowTime is the injectable clock (tests override via SetDiscoveryNow).
var nowTime = defaultNow

func defaultNow() time.Time { return time.Now().UTC() }

// classifyConferenceLink is the discovery-side wrapper around the shared
// classifier. It answers the same question as scraper/patterns/classify.py:
// does this URL look like a conference/CFP page?
func classifyConferenceLink(url string) (bool, string) {
	return conf.ClassifyLink(url, nowTime())
}

// Anchor is one discovered candidate link and the reason it passed the filter.
type Anchor struct {
	URL    string
	Reason string
}

// classifyAnchors parses a homepage and returns the anchors that classify as
// conference/CFP links, plus how many matched (the change detector's signal).
// Every <a href> is run through classify_link, exactly like the Python runner.
func classifyAnchors(body, base string) ([]Anchor, int) {
	hrefs := extractAnchors(body, base)
	out := make([]Anchor, 0, len(hrefs))
	for _, h := range hrefs {
		if accepted, reason := classifyConferenceLink(h); accepted {
			out = append(out, Anchor{URL: h, Reason: reason})
		}
	}
	return out, len(out)
}

// extractAnchors pulls absolute URLs from every anchor's href.
//
// It uses the HTML5 tokenizer rather than a regex: university pages contain
// unquoted attributes (`<a href=/conf-2027/>`), single quotes, missing closing
// tags and entity-encoded ampersands, all of which a regex silently drops.
func extractAnchors(htmlBody, base string) []string {
	doc, err := html.Parse(strings.NewReader(htmlBody))
	if err != nil {
		return nil
	}
	var out []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			if href, ok := anchorHref(n); ok {
				if u := absURL(base, href); u != "" {
					out = append(out, u)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

// anchorHref returns the first href attribute on an anchor element.
func anchorHref(n *html.Node) (string, bool) {
	for _, attr := range n.Attr {
		if strings.EqualFold(attr.Key, "href") {
			return strings.TrimSpace(attr.Val), true
		}
	}
	return "", false
}

// absURL resolves a relative href against the base URL. Non-navigational
// schemes are dropped; anything else is resolved with the standard rules
// (../, query strings, protocol-relative), matching urljoin.
func absURL(base, href string) string {
	if href == "" || strings.HasPrefix(href, "#") ||
		strings.HasPrefix(href, "javascript:") ||
		strings.HasPrefix(href, "mailto:") ||
		strings.HasPrefix(href, "tel:") {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(href)
	if err != nil {
		return ""
	}
	return b.ResolveReference(ref).String()
}
