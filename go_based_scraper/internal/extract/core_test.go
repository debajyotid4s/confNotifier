package extract

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestExtractConferencesUsesCallerContext proves a cancelled scrape cancels the
// in-flight completion. Before this, the request used context.Background() and
// kept running (and holding a key slot) after the run was told to stop.
func TestExtractConferencesUsesCallerContext(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer srv.Close()
	defer close(release)

	c := NewClient(ClientConfig{
		BaseURL: srv.URL, APIKey: "k", RPM: 30, RPD: 1000,
		Timeout: 30 * time.Second, Attempts: 1,
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	page := strings.Repeat("International conference call for papers. ", 10)
	_, err := ExtractConferences(ctx, page, "https://example.test/cfp", nil, time.Now(), c)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

// TestExtractConferencesShortPageSkipsModel keeps the free short-circuit: a
// page too short to be a CFP never spends an LLM call.
func TestExtractConferencesShortPageSkipsModel(t *testing.T) {
	c := NewClient(ClientConfig{BaseURL: "http://127.0.0.1:1", APIKey: "k"})
	out, err := ExtractConferences(context.Background(), "short", "https://x.test", nil, time.Now(), c)
	if err != nil || out != nil {
		t.Fatalf("short page: out=%v err=%v, want nil,nil", out, err)
	}
}
