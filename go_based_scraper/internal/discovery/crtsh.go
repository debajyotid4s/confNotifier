// Package discovery finds new conference candidate URLs from external
// sources. crt.sh monitors certificate-transparency logs for new TLS
// certificates issued to .ac.bd / .edu.bd domains, which is a strong signal
// that a Bangladeshi university is running a website (often hosting a CFP).
//
// This replaces the retired Python certspotter/crt.sh code with a cleaner,
// single-purpose implementation.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"confnotifier/internal/conf"
	"confnotifier/internal/store"
)

// crtShQueryURL is the crt.sh certificate-transparency endpoint.
const crtShQueryURL = "https://crt.sh/"

// defaultQueries are the base patterns watched for conference sites.
//
// crt.sh's JSON API rejects the '%' wildcard (it only honours it in the
// JavaScript search UI), so we query the bare TLD labels "ac.bd" / "edu.bd"
// instead. crt.sh treats a bare label as a broad match and returns every cert
// whose subject contains it — effectively a wildcard over the whole TLD.
//
// sust.edu and northsouth.edu are outside those TLDs and their homepages block
// automated visitors, so the log is the best way to see their new subdomains.
var defaultQueries = append([]string{"ac.bd", "edu.bd"}, blockedDomains...)

var blockedDomains = []string{"sust.edu", "northsouth.edu"}

// crtWorkers is how many queries run at once: crt.sh is slow and rate-limited.
const crtWorkers = 2

// Client fetches crt.sh results.
type Client struct {
	http    *http.Client
	queries []string
}

// NewClient builds a crt.sh discovery client.
func NewClient(queries []string) *Client {
	if len(queries) == 0 {
		queries = defaultQueries
	}
	return &Client{
		http:    &http.Client{Timeout: 90 * time.Second},
		queries: queries,
	}
}

// crtRow is one certificate-transparency log entry.
type crtRow struct {
	CommonName string          `json:"common_name"`
	NameValues json.RawMessage `json:"name_value"`
}

// nameValues parses the name_value field, which may be a JSON array of strings
// or a single string. crt.sh packs every SAN of a certificate into one string
// separated by newlines, so each entry is split again — otherwise the whole
// blob is stored as one "URL", which silently breaks extraction (invalid URL)
// and floods the log with bare hostnames.
func (r crtRow) nameValues() []string {
	var raw []string
	if len(r.NameValues) > 0 && r.NameValues[0] == '[' {
		_ = json.Unmarshal(r.NameValues, &raw)
	} else if len(r.NameValues) > 0 {
		var s string
		if err := json.Unmarshal(r.NameValues, &s); err == nil {
			raw = []string{s}
		}
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		for _, line := range strings.Split(entry, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
	}
	return out
}

// FetchCertificates returns all subject names from crt.sh for the watched
// patterns, along with the errors of the queries that failed.
func (c *Client) FetchCertificates(ctx context.Context) ([]string, error) {
	raws, fetchErrs := make([][]byte, len(c.queries)), make([]error, len(c.queries))
	slots := make(chan struct{}, crtWorkers)
	var wg sync.WaitGroup
	for i, q := range c.queries {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			raws[i], fetchErrs[i] = c.fetchCrtSh(ctx, q)
		})
	}
	wg.Wait()

	seen := map[string]bool{}
	var names []string
	var errs []error
	for i, q := range c.queries {
		raw, err := raws[i], fetchErrs[i]
		if err != nil {
			// crt.sh is flaky: one failed query must not cost the others.
			errs = append(errs, fmt.Errorf("crt.sh query %q: %w", q, err))
			continue
		}
		var rows []crtRow
		if err := json.Unmarshal(raw, &rows); err != nil {
			errs = append(errs, fmt.Errorf("parse crt.sh %q: %w", q, err))
			continue
		}
		for _, row := range rows {
			for _, name := range row.nameValues() {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				domain := normalizeCertName(name)
				if domain == "" || seen[domain] {
					continue
				}
				seen[domain] = true
				names = append(names, domain)
			}
		}
	}
	return names, errors.Join(errs...)
}

// crtRetryWait is the pause before asking again after a server error; crt.sh
// often recovers within a minute. The sweep runs beside the site scans, so
// waiting costs the run nothing.
var crtRetryWait = 20 * time.Second

// crtAttempts is how often one query is tried.
const crtAttempts = 3

func (c *Client) fetchCrtSh(ctx context.Context, query string) (body []byte, err error) {
	for attempt := 1; ; attempt++ {
		body, err = c.askCrtSh(ctx, query)
		var status httpStatusError
		if !errors.As(err, &status) || status < 500 || attempt == crtAttempts {
			return body, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(crtRetryWait):
		}
	}
}

func (c *Client) askCrtSh(ctx context.Context, query string) ([]byte, error) {
	// crt.sh's JSON API rejects the '%' wildcard and treats "LIKE <label>" as
	// an exact match (returning nothing for a bare label), so we pass the TLD
	// label as-is. A bare label matches every cert whose subject contains it,
	// which is the wildcard behaviour we want.
	u := crtShQueryURL + "?q=" + url.QueryEscape(query) + "&output=json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "confNotifier-discovery/1.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("crt.sh %w (url=%s)", httpStatusError(resp.StatusCode), u)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 20<<20))
}

// normalizeCertName cleans a cert subject name for queueing.
// crt.sh returns names like "foo.bar.ac.bd" or "*.ac.bd"; we keep the full
// hostname (minus any wildcard prefix) so CFP subdomains are discoverable.
func normalizeCertName(name string) string {
	name = strings.ToLower(strings.TrimPrefix(name, "*."))
	name = strings.TrimSuffix(name, ".")
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "\\") || strings.ContainsAny(name, " \t\r\n") {
		return ""
	}
	return name
}

// Discover runs one discovery pass: fetch certs, filter to conference-worthy
// domains, and queue them as pending seen_links. When dryRun is true the sweep
// still runs and returns the count of new candidates, but persists nothing —
// keeping a scrape dry run fully read-only.
//
// The filter is the strict hostname classifier, not a small prefix blacklist:
// a certificate log covers every academic host, most of which are mail
// servers, portals and school homepages, and extracting those wastes the
// entire LLM budget.
func Discover(ctx context.Context, p *store.Pool, client *Client, dryRun bool, now time.Time) (int, error) {
	names, fetchErr := client.FetchCertificates(ctx)
	var candidates []string
	for _, name := range names {
		if isConferenceDomain(name, now) {
			candidates = append(candidates, "https://"+name)
		}
	}
	if len(candidates) == 0 {
		return 0, fetchErr
	}
	if dryRun {
		n, err := store.CountUnseen(ctx, p, candidates)
		return n, errors.Join(fetchErr, err)
	}
	rows := make([]store.SeenLink, 0, len(candidates))
	for _, c := range candidates {
		rows = append(rows, store.SeenLink{URL: c, Source: "crt.sh"})
	}
	n, err := store.QueueNewLinks(ctx, p, rows)
	return n, errors.Join(fetchErr, err)
}

// isConferenceDomain filters cert names to those likely to host a conference.
// It watches the Bangladesh academic TLDs and then applies the shared strict
// hostname classifier (infra labels, stale editions, and a required positive
// event/acronym signal).
func isConferenceDomain(name string, now time.Time) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, domain := range append([]string{"ac.bd", "edu.bd"}, blockedDomains...) {
		if strings.HasSuffix(lower, "."+domain) {
			return conf.IsConferenceHostname(lower, now)
		}
	}
	return false
}
