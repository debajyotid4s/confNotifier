package discovery

import (
	"context"
	"sync"
	"testing"

	"github.com/chromedp/chromedp"
)

// Tabs share one Chrome only if it already runs when the first tab opens.
func TestPagesShareOneChrome(t *testing.T) {
	b := NewBrowserFetcher("")
	if !b.available() {
		t.Skip("no Chrome")
	}
	defer b.Close()
	base := site(t, map[string]string{"/": htmlPage("Shared")})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := b.fetch(context.Background(), base); err != nil {
				t.Errorf("fetch: %v", err)
			}
		})
	}
	wg.Wait()
	root, err := b.session()
	if err != nil {
		t.Fatal(err)
	}
	if chromedp.FromContext(root).Browser == nil {
		t.Error("the shared browser is not running, so every page started its own")
	}
	if b.starts != 1 {
		t.Errorf("Chrome started %d times, want 1", b.starts)
	}
}
