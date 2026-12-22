// URL canonicalisation: parsing and URL struct.
package conf

import (
	"regexp"
	"strings"
)

// simpleURL is a minimal parsed URL representation.
type simpleURL struct {
	Scheme string
	Host   string // lowercased host, no userinfo and no port
	Path   string
	Query  string
}

// schemeRe validates a URL scheme the way Python's urlparse does: it must start
// with a letter and contain only alphanumerics, '+', '-' or '.'. "root_year:..."
// is therefore not a scheme at all, and such candidates are returned untouched.
var schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*$`)

// parseSimpleURL splits a URL into scheme, host, path and query.
//
// The host carries no userinfo and no port, matching Python's urlparse().hostname.
// Any scheme is accepted here; callers that require http(s) check Scheme
// themselves (see ClassifyLink), exactly as Python's classify_link does.
func parseSimpleURL(raw string) *simpleURL {
	sep := strings.Index(raw, "://")
	if sep <= 0 {
		return nil
	}
	scheme := raw[:sep]
	if !schemeRe.MatchString(scheme) {
		return nil
	}
	// Everything after the colon. Python only yields a hostname when that
	// remainder starts with "//"; a bare "scheme:opaque" string has no host.
	after := raw[sep+1:]
	if !strings.HasPrefix(after, "//") {
		return &simpleURL{Scheme: scheme, Path: after}
	}
	after = after[2:]
	hostEnd := len(after)
	for i, c := range after {
		if c == '/' || c == '?' || c == '#' {
			hostEnd = i
			break
		}
	}
	host := authorityHost(after[:hostEnd])
	rest := after[hostEnd:]
	if rest == "" {
		return &simpleURL{Scheme: scheme, Host: host, Path: "/"}
	}
	if idx := strings.IndexByte(rest, '#'); idx != -1 {
		rest = rest[:idx]
	}
	path, query, _ := strings.Cut(rest, "?")
	return &simpleURL{Scheme: scheme, Host: host, Path: path, Query: query}
}

// authorityHost reduces an authority ("user:pw@Host:port") to its bare host,
// handling bracketed IPv6 literals.
func authorityHost(authority string) string {
	if idx := strings.LastIndexByte(authority, '@'); idx != -1 {
		authority = authority[idx+1:]
	}
	if strings.HasPrefix(authority, "[") {
		if end := strings.IndexByte(authority, ']'); end != -1 {
			return authority[:end+1]
		}
		return authority
	}
	if idx := strings.LastIndexByte(authority, ':'); idx != -1 {
		return authority[:idx]
	}
	return authority
}
