//go:build integration

// The certificate-transparency sweep is the one net that catches a conference
// subdomain link-discovery has never observed. These tests prove it queues
// candidates, using a mock crt.sh server so no live network is needed.
//
// They call Discover directly rather than Discoverer.Run: Run also scans every
// configured homepage over the real network, which takes minutes and made this
// package's suite time out. The wiring in Run is a single Discover call and is
// covered by TestDiscovererRunIsCancellable.
package discovery

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"confnotifier/internal/store"
)

func crtPool(t *testing.T) *store.Pool {
	t.Helper()
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := store.NewPool(ctx)
	if err != nil {
		t.Skipf("db unavailable: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM seen_links WHERE source = 'crt.sh' AND url LIKE $1`, "https://newconf.%")
		pool.Close()
	})
	return pool
}

func TestDiscoverQueuesCertificateCandidates(t *testing.T) {
	ctx := context.Background()
	pool := crtPool(t)

	srv := newMockCrtServer(map[string]string{
		"ac.bd":  `[{"common_name":"newconf.kuet.ac.bd","name_value":["newconf.kuet.ac.bd"]}]`,
		"edu.bd": `[]`,
	})
	defer srv.close()

	client := NewClient(nil)
	client.http = &http.Client{Transport: redirectTransport{target: srv.server.URL}}

	n, err := Discover(ctx, pool, client, false, time.Now())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if n != 1 {
		t.Fatalf("queued %d candidate(s), want 1", n)
	}
	var url, source, status string
	err = pool.QueryRow(ctx,
		`SELECT url, source, status FROM seen_links WHERE url = $1`,
		"https://newconf.kuet.ac.bd").Scan(&url, &source, &status)
	if err != nil {
		t.Fatalf("candidate was not queued: %v", err)
	}
	if source != "crt.sh" || status != "pending" {
		t.Errorf("queued as source=%q status=%q, want crt.sh/pending", source, status)
	}
}
