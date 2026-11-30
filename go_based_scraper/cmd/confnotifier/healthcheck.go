package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

// runHealthcheck is a one-shot liveness probe for the container HEALTHCHECK.
// It GETs the running API's /health endpoint once and exits 0 on HTTP 200,
// non-zero otherwise, so Docker reports the container healthy only while the
// API actually responds (it never starts a second server on the same port).
// The target is configurable via HEALTHCHECK_URL (default
// http://localhost:PORT/health, PORT defaulting to 8080).
func runHealthcheck() {
	url := healthcheckURL()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := probeHealth(ctx, url); err != nil {
		log.Fatalf("healthcheck: %v", err)
	}
	log.Printf("healthcheck: %s ok", url)
}

// healthcheckURL resolves the probe target, honoring HEALTHCHECK_URL and
// falling back to http://localhost:PORT/health (PORT default 8080).
func healthcheckURL() string {
	if url := os.Getenv("HEALTHCHECK_URL"); url != "" {
		return url
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return "http://localhost:" + port + "/health"
}

// probeHealth performs one GET against url and returns nil only on HTTP 200,
// so a non-zero exit (via runHealthcheck's log.Fatalf) marks the container
// unhealthy. It never starts a server.
func probeHealth(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("probe %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", url, resp.StatusCode)
	}
	return nil
}
