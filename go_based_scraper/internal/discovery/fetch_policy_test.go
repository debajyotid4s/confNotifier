package discovery

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// TestSSRFGuardBlocksLoopback: the production fetcher must refuse a loopback
// target before any request is made, even though the port is live.
func TestSSRFGuardBlocksLoopback(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
	}))
	defer srv.Close()

	_, err := NewHTTPFetcher().fetchBody(context.Background(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "ssrf") {
		t.Fatalf("want an ssrf refusal, got %v", err)
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("server was reached %d time(s) despite the guard", n)
	}
}

// TestSSRFGuardBlocksHostnameThatResolvesLocally: the check runs at connect
// time on the resolved address, so a hostname pointing at loopback is refused
// too (this is what stops DNS-rebinding and redirect tricks).
func TestSSRFGuardBlocksHostnameThatResolvesLocally(t *testing.T) {
	url := "http://localhost:9/unreachable"
	_, err := NewHTTPFetcher().fetchBody(context.Background(), url)
	if err == nil {
		t.Fatal("want an error for a hostname resolving to loopback")
	}
	if !strings.Contains(err.Error(), "ssrf") && !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("error should name the refusal, got %v", err)
	}
}

// TestGuardTargetRejectsNonPublicLiterals covers the pre-request checks.
func TestGuardTargetRejectsNonPublicLiterals(t *testing.T) {
	for _, raw := range []string{
		"http://127.0.0.1/", "http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/", "http://[::1]/", "file:///etc/passwd",
	} {
		if err := guardTarget(raw); err == nil {
			t.Errorf("%s was allowed", raw)
		}
	}
	if err := guardTarget("https://du.ac.bd/cfp"); err != nil {
		t.Errorf("public URL rejected: %v", err)
	}
}

// TestTLSVerifiedByDefault: a self-signed certificate must fail unless the host
// is explicitly allowlisted.
func TestTLSVerifiedByDefault(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("conference page ", 10)))
	}))
	defer srv.Close()

	f := newHTTPFetcher(false, nil)
	if _, err := f.fetchBody(context.Background(), srv.URL); err == nil {
		t.Fatal("self-signed certificate accepted without an allowlist entry")
	}
}

// TestTLSAllowlistSkipsVerification: the same certificate succeeds once its
// host is on the explicit allowlist.
func TestTLSAllowlistSkipsVerification(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("conference page ", 10)))
	}))
	defer srv.Close()

	f := newHTTPFetcher(false, map[string]bool{"127.0.0.1": true})
	body, err := f.fetchBody(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("allowlisted host failed: %v", err)
	}
	if !strings.Contains(body, "conference page") {
		t.Fatalf("unexpected body: %q", body)
	}
}

// markerTransport records which transport a request was routed through.
type markerTransport struct{ name string }

func (m markerTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("routed via %s", m.name)
}

// TestTLSAllowlistIsWwwInsensitive: one allowlist entry covers both the bare
// and www. forms, because the homepage loader tries www.<domain> first. Without
// this, "kuet.ac.bd" would never match a request to "www.kuet.ac.bd".
func TestTLSAllowlistIsWwwInsensitive(t *testing.T) {
	router := &tlsRouter{
		verified:  markerTransport{"verified"},
		insecure:  markerTransport{"insecure"},
		allowlist: map[string]bool{normalizeTLSHost("WWW.Kuet.ac.bd"): true},
	}
	for _, host := range []string{"https://www.kuet.ac.bd/x", "https://kuet.ac.bd/x", "https://KuEt.ac.BD/x"} {
		req, _ := http.NewRequest(http.MethodGet, host, nil)
		_, err := router.RoundTrip(req)
		if err == nil || !strings.Contains(err.Error(), "insecure") {
			t.Errorf("host %s was not routed to the insecure transport", host)
		}
	}
	// A non-allowlisted host must still be verified.
	req, _ := http.NewRequest(http.MethodGet, "https://example.edu/x", nil)
	if _, err := router.RoundTrip(req); err == nil || !strings.Contains(err.Error(), "verified") {
		t.Error("a non-allowlisted host must use the verified transport")
	}
}
