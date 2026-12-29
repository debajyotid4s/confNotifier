package discovery

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"confnotifier/internal/store"
)

// A homepage loaded through Chrome must yield the same links as over HTTP.
// Chrome used to return bare text, so such a site counted as having 0 links
// and raised a false "Homepage change detected".
func TestBrowserHomepageKeepsLinks(t *testing.T) {
	if discoverChrome() == "" {
		t.Skip("no Chrome binary available")
	}
	const page = `<html><head><title>University</title></head><body>
		<p>Welcome to the university. Notices, admissions, departments, research and events are listed on this page for students and staff.</p>
		<a href="/international-conference-on-ai-2027/">Conference</a></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, page)
	}))
	defer srv.Close()

	browser := NewBrowserFetcher("")
	defer browser.Close()
	if _, err := browser.fetch(context.Background(), srv.URL); err != nil {
		t.Skipf("headless Chrome unavailable in this environment: %v", err)
	}
	loader := &homepageLoader{
		http: NewFetcherForTest(), browser: browser, log: log.New(io.Discard, "", 0),
		strategies: map[string]store.DomainStrategy{
			"uni.example": {Strategy: tierBrowser, LoadedURL: srv.URL},
		},
	}
	body, usedURL, tier, _ := loader.Load(context.Background(), "uni.example")
	if tier != tierBrowser {
		t.Fatalf("tier = %q, want the remembered browser tier", tier)
	}
	if _, matched := classifyAnchors(body, usedURL); matched != 1 {
		t.Errorf("Chrome-loaded homepage gave %d conference link(s), want 1", matched)
	}

	// The extractor still gets prose, not markup.
	if text := sanitizeRendered(body); strings.Contains(text, "<a ") {
		t.Errorf("extraction text still contains markup: %q", text)
	}
}
