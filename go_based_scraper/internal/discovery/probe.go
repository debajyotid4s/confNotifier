package discovery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// maxFetchBytes bounds one page body. Conference pages are small; an unbounded
// read on a huge asset is a memory risk, and extraction only keeps 14k chars.
const maxFetchBytes = 5 << 20

// probeTimeout bounds a single HTTP fetch during probing.
const probeTimeout = 10 * time.Second

// userAgent is a browser UA so bare requests look like a real visitor.
const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"

// httpStatusError is an answer other than 200.
type httpStatusError int

func (e httpStatusError) Error() string { return fmt.Sprintf("HTTP %d", int(e)) }

// pageNotFound reports that the page does not exist, so a browser would not find
// it either.
func pageNotFound(err error) bool {
	var status httpStatusError
	return errors.As(err, &status) && (status == http.StatusNotFound || status == http.StatusGone)
}

// refused reports a site that is up but does not answer us: it blocks automated
// visitors, or never replies to this network.
func refused(err error) bool {
	var status httpStatusError
	if errors.As(err, &status) {
		return status == http.StatusForbidden || status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable
	}
	var timeout net.Error
	return errors.As(err, &timeout) && timeout.Timeout()
}

// HTTPFetcher is the cheapest transport tier: a plain GET with a browser UA.
// Python's curl tier is folded in here — a second GET with a slightly longer
// timeout and a different UA — rather than shelling out to the curl binary.
type HTTPFetcher struct {
	tiers        []httpTier
	guardPrivate bool // refuse loopback/private targets (see safeDialContext)
}

type httpTier struct {
	client    *http.Client
	userAgent string
}

// NewHTTPFetcher builds the production fetcher: certificates verified unless
// the host is in INSECURE_TLS_HOSTS, and no connection to a non-public address.
func NewHTTPFetcher() *HTTPFetcher {
	return newHTTPFetcher(true, insecureTLSHostsFromEnv())
}

// NewFetcherForTest reaches loopback servers, which the production dialer
// deliberately blocks. Test-only; exported because pipeline tests build probes.
func NewFetcherForTest() *HTTPFetcher {
	return newHTTPFetcher(false, nil)
}

// fetchBody runs each HTTP tier in turn and returns the first non-empty body.
func (f *HTTPFetcher) fetchBody(ctx context.Context, url string) (string, error) {
	if f.guardPrivate {
		if err := guardTarget(url); err != nil {
			return "", err
		}
	}
	var lastErr error
	for _, t := range f.tiers {
		body, err := t.get(ctx, url)
		if err != nil {
			lastErr = err
			continue
		}
		if body != "" {
			return body, nil
		}
	}
	if lastErr == nil {
		return "", nil
	}
	return "", lastErr
}

func (t httpTier) get(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", t.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := t.client.Do(req)
	if err != nil {
		warnUnverifiedHost(url, err)
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", httpStatusError(resp.StatusCode)
	}
	buf, _ := io.ReadAll(io.LimitReader(resp.Body, maxFetchBytes))
	body := strings.TrimSpace(string(buf))
	if len(body) <= 50 {
		return "", nil
	}
	return body, nil
}
