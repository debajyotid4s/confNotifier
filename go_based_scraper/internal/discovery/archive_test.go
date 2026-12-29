package discovery

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// archiveServer has one copy of every page, taken at the given time.
func archiveServer(t *testing.T, taken time.Time, body string) *ArchiveFetcher {
	t.Helper()
	stamp := taken.UTC().Format("20060102150405")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/cdx/") {
			_, _ = io.WriteString(w, stamp+" "+r.URL.Query().Get("url")+"\n")
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return &ArchiveFetcher{client: srv.Client(), base: srv.URL}
}

func blockedSite(status int) roundTrip {
	return func(*http.Request) (*http.Response, error) { return reply(status, "") }
}

func TestBlockedHomepageUsesArchive(t *testing.T) {
	copied := "<html><title>SUST</title><body>" + filler +
		`<a href="https://web.archive.org/web/20261201000000/https://icx2027.sust.edu/">ICX</a>` +
		`<a href="/web/20261201000000/https://www.sust.edu/icy-2027">ICY</a></body></html>`
	l := fakeLoader(blockedSite(403))
	l.log = log.New(io.Discard, "", 0)
	l.archive = archiveServer(t, time.Now().Add(-90*24*time.Hour), copied)
	body, url, tier, why := l.Load(context.Background(), "sust.edu")
	if tier != tierArchive || url != "https://www.sust.edu" {
		t.Fatalf("tier = %q, url = %q, err = %v", tier, url, why)
	}
	if got := strings.Join(extractAnchors(body, url), " "); got != "https://icx2027.sust.edu/ https://www.sust.edu/icy-2027" {
		t.Errorf("links = %q, want the original addresses", got)
	}
	if why == nil || !strings.Contains(why.Error(), "HTTP 403") {
		t.Errorf("reason = %v, want the live site's 403", why)
	}
	l.archive = archiveServer(t, time.Now().Add(-2*archiveHomepageAge), copied)
	if body, _, _, _ := l.Load(context.Background(), "sust.edu"); body != "" {
		t.Error("used a copy that is too old")
	}
}

func TestExtractionUsesArchiveOnlyWhenRefused(t *testing.T) {
	for status, want := range map[int]bool{403: true, 503: true, 404: false, 500: false} {
		p := NewTieredProbe(fakeLoader(blockedSite(status)).http, nil, false).
			WithArchive(archiveServer(t, time.Now().Add(-24*time.Hour), htmlPage("ICX 2027")))
		text, err := p.FetchForExtraction(context.Background(), "https://icx.sust.edu/")
		if (err == nil) != want {
			t.Errorf("HTTP %d: text %q, err %v, want archive used = %v", status, text, err, want)
		}
		if _, err := p.WithoutArchive().FetchForExtraction(context.Background(), "https://icx.sust.edu/"); err == nil {
			t.Errorf("HTTP %d: the live-only probe read an archive copy", status)
		}
	}
	p := NewTieredProbe(fakeLoader(blockedSite(403)).http, nil, false).
		WithArchive(archiveServer(t, time.Now().Add(-2*archivePageAge), htmlPage("ICX 2027")))
	if _, err := p.FetchForExtraction(context.Background(), "https://icx.sust.edu/"); err == nil {
		t.Error("read deadlines from a copy that is too old")
	}
}

func TestConferenceDomainsOfBlockedSites(t *testing.T) {
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	for host, want := range map[string]bool{
		"icerie2027.sust.edu": true, "icap2024.sust.edu": false, "mail.sust.edu": false,
		"icerie2027.northsouth.edu": true, "icerie2027.harvard.edu": false,
	} {
		if got := isConferenceDomain(host, now); got != want {
			t.Errorf("%s = %v, want %v", host, got, want)
		}
	}
}

func TestProbeAsksClosedHostOnce(t *testing.T) {
	for status, want := range map[int]int{403: 1, 404: 3} {
		asked := map[string]bool{}
		p := NewTieredProbe(fakeLoader(func(r *http.Request) (*http.Response, error) {
			asked[r.URL.String()] = true
			return reply(status, "")
		}).http, nil, true)
		for _, path := range []string{"/2028/", "/2027/", "/"} {
			_, _ = p.verified(context.Background(), "https://icx.edu.bd"+path, 2027, 2026)
		}
		if len(asked) != want {
			t.Errorf("HTTP %d: asked %d addresses, want %d", status, len(asked), want)
		}
	}
}
