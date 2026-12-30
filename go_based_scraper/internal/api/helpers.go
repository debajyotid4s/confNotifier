// Small shared helpers: env defaults, client IP, JSON null.
package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// errBadAlg rejects any non-HMAC signing method (e.g. alg=none or RSA when we
// expect HS256), so a token signed with a different algorithm can't slip in.
var errBadAlg = errors.New("unexpected JWT signing method")

func port() string {
	return getenvDefault("PORT", "8080")
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			return n
		}
	}
	return def
}

// chanSignal returns a channel that fires on SIGINT/SIGTERM.
func chanSignal() <-chan os.Signal {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	return ch
}

func getenvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// clientIP is the address of the caller, for rate limits and the login history.
// Behind a proxy (TRUST_PROXY, on by default) it comes from CF-Connecting-IP:
// Render serves through Cloudflare, which sets that header itself. The first
// X-Forwarded-For entry is only the fallback, since a client can invent it.
// With TRUST_PROXY=0 both are ignored.
func clientIP(r *http.Request) string {
	if getenvDefault("TRUST_PROXY", "1") == "1" {
		if ip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); ip != "" {
			return ip
		}
		first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	// Without the port, which changes with every connection.
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// optStr returns s, or nil (JSON null) when s is empty. The Python contract
// serialises a NULL database column to JSON null; the queries read
// NULL as "", so we map "" back to nil to keep the wire shape identical.
func optStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nowDate returns today's date as a YYYY-MM-ISO string (UTC), for deadline
// comparison. Dates compare correctly as strings in this format.
func nowDate() string {
	return time.Now().UTC().Format("2006-01-02")
}
