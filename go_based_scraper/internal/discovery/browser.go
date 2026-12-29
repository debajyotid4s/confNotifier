package discovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// errNoBrowser means no Chrome binary was found at any known path.
var errNoBrowser = errors.New("browser unavailable: no Chrome binary found")

// BrowserFetcher is the most expensive transport tier: a headless Chrome that
// executes JavaScript, so it can read content a plain GET cannot see.
//
// It mirrors HTTPFetcher's single-method contract (fetch one URL → body or
// empty) so TieredProbe can treat it as just another escalation tier. This is
// the Go port of scraper/sources/special/probe.py's Playwright tier: requests
// and curl are tried first, and the browser only engages when a body is
// fetched but fails verification (or the cheap tiers yield nothing).
//
// Cloudflare "Confirm you are human" JS challenges are defeated the same way
// the Python scraper does it: a stealth context (navigator.webdriver hidden,
// chrome object, plugins, languages) plus a human-like scroll, which lets the
// tick/checkbox resolve on its own after a short wait.
type BrowserFetcher struct {
	// chromePath is the Chrome/Chromium binary; "" means auto-discover.
	chromePath string

	mu     sync.Mutex
	root   context.Context    // shared browser session (nil until first use)
	stop   context.CancelFunc // cancels the session and its allocator
	starts int                // Chrome processes started (tests assert 1)
}

// NewBrowserFetcher builds a headless-Chrome fetcher. chromePath may be empty,
// in which case the well-known system locations are searched.
func NewBrowserFetcher(chromePath string) *BrowserFetcher {
	if chromePath == "" {
		chromePath = discoverChrome()
	}
	return &BrowserFetcher{chromePath: chromePath}
}

// stealthInit patches the browser fingerprint so Cloudflare's JS challenge
// treats the page as a real desktop browser and resolves its "confirm you are
// human" tick automatically. Mirrors playwright_stealth in the Python scraper.
const stealthInit = `
Object.defineProperty(navigator, 'webdriver', {get: () => undefined});
window.navigator.chrome = {runtime: {}};
Object.defineProperty(navigator, 'plugins', {get: () => [1, 2, 3, 4, 5]});
Object.defineProperty(navigator, 'languages', {get: () => ['en-US', 'en']});
1;
`

// browserOptions starts from chromedp's defaults: they carry --headless,
// --no-first-run and --remote-debugging-port. Without them Chrome opens a
// *headful* window, which hangs or fails where there is no display (CI,
// containers). The stealth flags are applied on top.
func browserOptions() []chromedp.ExecAllocatorOption {
	opts := make([]chromedp.ExecAllocatorOption, 0, len(chromedp.DefaultExecAllocatorOptions)+5)
	opts = append(opts, chromedp.DefaultExecAllocatorOptions[:]...)
	return append(opts,
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("window-size", "1920,1080"),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"),
	)
}

// available reports whether a Chrome binary was found.
func (b *BrowserFetcher) available() bool {
	return b != nil && b.chromePath != "" && chromeExists(b.chromePath)
}

// session returns the process-wide browser context, starting Chrome on first
// use. One browser is reused by every fetch; each call opens its own tab, which
// is what keeps a run over many JS-only sites from paying startup per page.
func (b *BrowserFetcher) session() (context.Context, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.root != nil && b.root.Err() == nil {
		return b.root, nil
	}
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), browserOptions()...)
	root, cancelRoot := chromedp.NewContext(allocCtx)
	stop := func() { cancelRoot(); cancelAlloc() }
	// Start Chrome now. Tabs only share a browser that is already running; a tab
	// opened from an idle context starts a Chrome of its own.
	if _, err := chromedp.Run(root, chromedp.Steps()); err != nil {
		stop()
		return nil, fmt.Errorf("browser start: %w", err)
	}
	b.root, b.stop = root, stop
	b.starts++
	return root, nil
}

// reset forgets the current session so the next fetch starts Chrome again. Used
// when the browser itself failed to start, so one bad start does not poison
// every later page.
func (b *BrowserFetcher) reset() {
	b.mu.Lock()
	stop := b.stop
	b.root, b.stop = nil, nil
	b.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// Close shuts the shared browser down.
func (b *BrowserFetcher) Close() { b.reset() }

// injectStealth returns an action that patches the browser fingerprint via
// page.addScriptToEvaluateOnNewDocument, attaching the CDP session first so the
// call succeeds. It degrades to a no-op (never a hard error) so a browser
// hiccup simply falls back to the earlier HTTP tiers.
func injectStealth(ctx context.Context) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		if _, stop := t.Subscribe(page.AddScriptToEvaluateOnNewDocument.Method); stop != nil {
			defer stop()
		}
		if _, err := cdp.Call(ctx, t, page.AddScriptToEvaluateOnNewDocument,
			page.AddScriptToEvaluateOnNewDocumentParams{Source: stealthInit, RunImmediately: ptrBool(true)}); err != nil {
			return err
		}
		return nil
	})
}

// ptrBool returns a pointer to b, for CDP bool params.
func ptrBool(b bool) *bool { return &b }

// chromeExists reports whether path is a readable executable file.
func chromeExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// discoverChrome searches common install locations for a usable Chrome binary.
func discoverChrome() string {
	candidates := []string{
		os.Getenv("BROWSER_PATH"),
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/opt/google/chrome/chrome",
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}
