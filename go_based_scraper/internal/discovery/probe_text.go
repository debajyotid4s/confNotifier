package discovery

import (
	"net"
	"regexp"
	"strings"
)

// LooksLikeShell reports whether a fetched body is a JS/challenge stub rather
// than a real page. Extraction uses it to decide whether the browser tier is
// worth launching; a 200 carrying "Just a moment..." is a miss, not a page.
func LooksLikeShell(body string) bool {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return true
	}
	if isCloudflareChallenge(body) {
		return true
	}
	return len(strings.TrimSpace(stripHTML(body))) < 120
}

// resolves reports whether a hostname has a DNS record — cheaper than an HTTP
// probe. Used to skip subdomain probes that don't exist. It is a var (not a
// func) so tests can stub DNS resolution.
var resolves = func(url string) bool {
	host := hostname(url)
	if host == "" {
		return false
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return false
	}
	return len(ips) > 0
}

// hostname extracts the host from a URL without importing net/url per-call.
func hostname(url string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
	s = strings.SplitN(s, "/", 2)[0]
	s = strings.SplitN(s, "?", 2)[0]
	s = strings.SplitN(s, "#", 2)[0]
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[:i]
	}
	return s
}

// stripHTML removes tags, scripts and style blocks, collapsing whitespace.
func stripHTML(html string) string {
	for _, re := range []struct {
		name string
		expr *regexp.Regexp
	}{
		{"script", regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)},
		{"style", regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)},
		{"tag", regexp.MustCompile(`(?is)<[^>]+>`)},
	} {
		html = re.expr.ReplaceAllString(html, " ")
	}
	// Decode the few entities that appear in scraped university text.
	html = strings.ReplaceAll(html, "&nbsp;", " ")
	html = strings.ReplaceAll(html, "&amp;", "&")
	html = strings.ReplaceAll(html, "&quot;", "\"")
	html = strings.ReplaceAll(html, "&#39;", "'")
	html = strings.ReplaceAll(html, "&lt;", "<")
	html = strings.ReplaceAll(html, "&gt;", ">")
	return html
}
