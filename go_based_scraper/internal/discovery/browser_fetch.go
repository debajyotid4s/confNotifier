package discovery

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// browserTimeout bounds a full page-load+render cycle.
const browserTimeout = 60 * time.Second

// browserChallengeBudget bounds total time spent clearing a Cloudflare
// "confirm you are human" JS challenge before giving up.
const browserChallengeBudget = 45 * time.Second

// browserChallengePause is how long to wait between scroll nudges while the
// challenge tick resolves.
const browserChallengePause = 5 * time.Second

// fetch navigates to url with the shared headless browser and returns the
// rendered HTML, like the HTTP tier: discovery needs the links and the title.
// Callers that want prose strip it. It returns an error naming the failing stage (never a silent
// empty body) so the caller can report why the browser tier did not help.
func (b *BrowserFetcher) fetch(ctx context.Context, url string) (string, error) {
	if !b.available() {
		return "", errNoBrowser
	}
	root, err := b.session()
	if err != nil {
		return "", err
	}
	tab, cancelTab := chromedp.NewContext(root)
	defer cancelTab()

	// chromedp needs a context that carries the tab, so the caller's
	// cancellation is wired through explicitly.
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-ctx.Done():
			cancelTab()
		case <-finished:
		}
	}()

	toCtx, cancelTo := context.WithTimeout(tab, browserTimeout)
	defer cancelTo()

	// Inject the stealth script into every new document before navigation.
	if _, err := chromedp.Run(toCtx, injectStealth(toCtx)); err != nil {
		// Running out of time is this page's problem. Other pages share this
		// Chrome, so restart it only when the browser itself failed.
		if toCtx.Err() == nil {
			b.reset()
		}
		return "", fmt.Errorf("browser stealth: %w", err)
	}

	if _, err := chromedp.Run(toCtx, chromedp.Steps(
		chromedp.Navigate(url),
		chromedp.WaitReady(chromedp.CSS("body")),
	)); err != nil {
		return "", fmt.Errorf("browser navigate: %w", err)
	}

	// Cloudflare "confirm you are human" challenges auto-resolve after a short
	// wait; the stealth fingerprint + human scroll nudge it along. Retry a few
	// times, re-reading the body, until the challenge clears and the real page
	// loads, or the budget runs out.
	deadline := time.Now().Add(browserChallengeBudget)
	for {
		finalURL, _ := chromedp.Run[string](toCtx, chromedp.Evaluate[string](`location.href`))
		body, err := chromedp.Run[string](toCtx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
		if err != nil {
			return "", fmt.Errorf("browser evaluate: %w", err)
		}
		// Challenge cleared AND we're past the challenge path → real page.
		if !isCloudflareChallenge(body) && !strings.Contains(finalURL, "__cf_chl") {
			if len(sanitizeRendered(body)) > 50 {
				return body, nil
			}
			// Body present but short: wait for full render, then retry once.
			if _, werr := chromedp.Run(toCtx, chromedp.Steps(
				chromedp.WaitReady(chromedp.CSS("body")),
				chromedp.Sleep(3*time.Second),
			)); werr == nil {
				body, _ = chromedp.Run[string](toCtx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
				if len(sanitizeRendered(body)) > 50 {
					return body, nil
				}
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("browser: challenge not cleared within %s", browserChallengeBudget)
		}
		// Nudge: scroll twice and wait for the tick to resolve.
		if _, err := chromedp.Run(toCtx, chromedp.Steps(
			chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
				_, e := chromedp.Run(ctx, chromedp.Evaluate[any](humanScrollJS))
				return e
			}),
			chromedp.Sleep(browserChallengePause),
			chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
				_, e := chromedp.Run(ctx, chromedp.Evaluate[any](humanScrollJS))
				return e
			}),
			chromedp.Sleep(browserChallengePause),
		)); err != nil {
			return "", fmt.Errorf("browser scroll: %w", err)
		}
	}
}

// humanScrollJS mimics a real user making small randomized scrolls with smooth
// behavior, which nudges Cloudflare's JS challenge to complete its "you are
// human" check. Mirrors scraper/browser/scroll.py::_human_like_scroll.
const humanScrollJS = `
(function() {
  for (var i = 0; i < 4; i++) {
    setTimeout(function() {
      window.scrollTo({top: Math.random() * 500, behavior: 'smooth'});
    }, i * 600);
  }
})();
1;
`

// cfChallengeSigs marks a Cloudflare "confirm you are human" challenge shell.
var cfChallengeSigs = []string{"challenge-form", "cf-challenge", "Just a moment", "__cf_chl", "__cfawvt"}

// cfScriptPath is on challenge pages, but Cloudflare also adds it to ordinary
// ones. Only a page with less text than challengeMaxText is then a challenge.
const (
	cfScriptPath     = "cdn-cgi/challenge"
	challengeMaxText = 1000
)

// isCloudflareChallenge reports whether html is a Cloudflare JS challenge shell.
func isCloudflareChallenge(html string) bool {
	for _, sig := range cfChallengeSigs {
		if strings.Contains(html, sig) {
			return true
		}
	}
	return strings.Contains(html, cfScriptPath) && len(strings.TrimSpace(stripHTML(html))) < challengeMaxText
}

// sanitizeRendered strips tags/scripts from a browser-rendered body and trims.
func sanitizeRendered(html string) string {
	text := stripHTML(html)
	return strings.TrimSpace(text)
}
