// Pre-extraction candidate filtering.
package conf

import (
	"strings"
	"time"
)

// FilterReason reports why url should be skipped before any fetch or LLM
// spend. An empty string means "go ahead".
//
// This is the gate the discovery sources feed into: infrastructure hosts,
// non-HTML URLs, junk path segments and stale editions can never be a CFP,
// and a bare hostname (no path) with no positive signal is a generic homepage,
// not a conference page. URLs that merely lack a signal but carry a path are
// left for the extractor — the page itself may still describe a CFP.
func FilterReason(url string, now time.Time) string {
	// A corrupted seen_links row (historically: a whole newline-joined crt.sh
	// SAN list stored as one "URL") can never be fetched; reject it before
	// net/http reports an opaque invalid-URL error.
	if strings.ContainsAny(url, "\r\n\t") {
		return "malformed"
	}
	accepted, reason := ClassifyLink(url, now)
	if accepted {
		return ""
	}
	switch reason {
	case "stale_year", "stale_wording",
		"blocked_host", "junk_segment", "non_html",
		"empty", "bad_scheme", "unparseable", "no_host":
		return reason
	case "no_signal":
		// A bare hostname with nothing conference-like in it is a generic
		// university/school homepage; the LLM call would be wasted.
		if p := parseSimpleURL(url); p != nil && (p.Path == "" || p.Path == "/") {
			return reason
		}
	}
	return ""
}

// IsStaleReason reports whether a FilterReason names a past edition (which
// keeps its own StaleURL outcome) rather than generic junk.
func IsStaleReason(reason string) bool {
	return reason == "stale_year" || reason == "stale_wording"
}
