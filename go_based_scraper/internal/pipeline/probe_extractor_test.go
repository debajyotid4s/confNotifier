package pipeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"confnotifier/internal/discovery"
)

func pageServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestProbeExtractorUsesHTTPTier(t *testing.T) {
	long := "<html><body><p>" + strings.Repeat("ICCCIT 2027 call for papers. ", 20) + "</p></body></html>"
	srv := pageServer(t, long)
	e := NewProbeExtractor(nil, nil)
	got, err := e.Extract(context.Background(), srv.URL)
	if err != nil || !strings.Contains(got, "ICCCIT 2027") {
		t.Fatalf("Extract = %q, %v", got, err)
	}
}

func TestProbeExtractorFailsWithoutUsableBody(t *testing.T) {
	srv := pageServer(t, "<html><body>Coming soon</body></html>")
	e := &ProbeExtractor{probe: discovery.NewTieredProbe(discovery.NewFetcherForTest(), nil, false)}
	if _, err := e.Extract(context.Background(), srv.URL); err == nil {
		t.Fatal("expected an error when HTTP is a shell and no browser is available")
	}
}

func TestProbeExtractorEscalatesToBrowser(t *testing.T) {
	shell := `<html><head><title>JS Page</title></head><body><div id="root"></div>
<script>document.getElementById('root').innerHTML='<h1>ICCCIT 2027</h1><p>Abstract deadline: 10 November 2026, full paper due 20 December 2026.</p>';</script></body></html>`
	srv := pageServer(t, shell)
	got, err := NewProbeExtractor(nil, nil).Extract(context.Background(), srv.URL)
	if err != nil {
		t.Skipf("headless Chrome unavailable: %v", err)
	}
	if !strings.Contains(got, "ICCCIT 2027") {
		t.Fatalf("browser tier did not render JS: %q", got)
	}
}
