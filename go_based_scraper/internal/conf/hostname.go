// Certificate-transparency hostname filter.
package conf

import (
	"strings"
	"time"
)

// IsConferenceHostname decides whether a bare DNS name (for example a name
// returned by certificate-transparency logs) is worth extracting.
//
// It is stricter than ClassifyLink because there is no path to carry a
// positive signal: the hostname label itself must look like an event or a
// known conference acronym. Infrastructure hosts (mail, webmail, portal,
// library, ...) and stale editions are rejected outright.
//
// Port of scraper/patterns/hostname.py::is_conference_hostname.
func IsConferenceHostname(name string, now time.Time) bool {
	host := strings.ToLower(strings.TrimSpace(name))
	host = strings.TrimPrefix(host, "*.")
	host = strings.Trim(host, ".")
	if host == "" || IsBlockedHost(host) {
		return false
	}
	labels := HostLabels(host)
	if len(labels) == 0 {
		return false
	}
	if containsString(InfraLabels, labels[0]) {
		return false
	}
	// A trailing year must not bypass the infrastructure list: "portal2027"
	// is still a portal.
	bare := yearSuffixRe.ReplaceAllString(labels[0], "")
	if containsString(InfraLabels, bare) || containsString(LookalikeWords, bare) {
		return false
	}
	if YearVerdict(host, now) == "stale" {
		return false
	}
	return PositiveSignal(labels, "") != ""
}
