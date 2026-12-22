// Transport policy: certificate verification, TLS allowlist, SSRF guard.
package discovery

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// insecureTLSHostsFromEnv reads INSECURE_TLS_HOSTS (comma-separated hostnames)
// — the explicit allowlist for sites that serve a private/self-signed cert
// (kuet, mist, bsmmu do). Every other host is verified normally.
//
// Hosts are stored www-insensitive (see normalizeTLSHost) so a single entry
// like "kuet.ac.bd" also covers the "www.kuet.ac.bd" variant the loader tries.
func insecureTLSHostsFromEnv() map[string]bool {
	out := map[string]bool{}
	for _, h := range strings.Split(os.Getenv("INSECURE_TLS_HOSTS"), ",") {
		if h = normalizeTLSHost(h); h != "" {
			out[h] = true
		}
	}
	return out
}

// normalizeTLSHost lowercases a hostname and strips a leading "www.", so the
// allowlist and the request hostname are compared on the same form.
func normalizeTLSHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	return strings.TrimPrefix(h, "www.")
}

// tlsRouter sends a request through the unverified transport only when its host
// is on the allowlist, so certificate checking is never globally disabled.
type tlsRouter struct {
	verified, insecure http.RoundTripper
	allowlist          map[string]bool
}

func (r *tlsRouter) RoundTrip(req *http.Request) (*http.Response, error) {
	if r.allowlist[normalizeTLSHost(req.URL.Hostname())] {
		return r.insecure.RoundTrip(req)
	}
	return r.verified.RoundTrip(req)
}

// newHTTPFetcher builds the two HTTP tiers sharing one policy: verified TLS
// except for allowlisted hosts, and (when guardPrivate) a dial-time block on
// loopback/private/link-local destinations.
func newHTTPFetcher(guardPrivate bool, allowlist map[string]bool) *HTTPFetcher {
	base := &http.Transport{
		DialContext:         safeDialContext(guardPrivate),
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConnsPerHost: 4,
	}
	unverified := base.Clone()
	unverified.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	router := &tlsRouter{verified: base, insecure: unverified, allowlist: allowlist}

	return &HTTPFetcher{
		guardPrivate: guardPrivate,
		tiers: []httpTier{
			{client: &http.Client{Timeout: probeTimeout, Transport: router}, userAgent: userAgent},
			{client: &http.Client{Timeout: 15 * time.Second, Transport: router}, userAgent: userAgent + " (probe)"},
		},
	}
}

// safeDialContext returns a dialer that refuses non-public destinations at
// connect time. The check runs on the resolved address, so a redirect or a DNS
// record that changes after the precheck still cannot reach an internal
// service.
func safeDialContext(guard bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: probeTimeout, KeepAlive: 30 * time.Second}
	if !guard {
		return d.DialContext
	}
	d.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil {
			return fmt.Errorf("ssrf: unparsable dial address %q", address)
		}
		if unsafeIP(ip) {
			return fmt.Errorf("ssrf: refusing connection to non-public address %s", ip)
		}
		return nil
	}
	return d.DialContext
}

// unsafeIP reports addresses a scraper must never connect to: loopback, RFC1918,
// link-local (cloud metadata), multicast and unspecified.
func unsafeIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// guardTarget rejects a URL before any request is made: wrong scheme, or a
// literal address in a blocked range. Hostname targets are covered by the
// dial-time check.
func guardTarget(raw string) error {
	u, err := neturl.Parse(raw)
	if err != nil {
		return fmt.Errorf("ssrf: unparsable url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("ssrf: blocked scheme %q", u.Scheme)
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && unsafeIP(ip) {
		return fmt.Errorf("ssrf: blocked address %s", ip)
	}
	return nil
}

// certWarned remembers hosts already reported, so a run logs each once.
var certWarned sync.Map

// warnUnverifiedHost logs a certificate failure with the fix: add the host to
// INSECURE_TLS_HOSTS only after confirming it really uses a private CA.
func warnUnverifiedHost(raw string, err error) {
	var certErr *tls.CertificateVerificationError
	if !errors.As(err, &certErr) {
		return
	}
	host := strings.ToLower(hostname(raw))
	if _, seen := certWarned.LoadOrStore(host, true); seen {
		return
	}
	log.Printf("discovery: TLS verification failed for %s (%v); if this site uses a "+
		"private CA, add it to INSECURE_TLS_HOSTS", host, err)
}
