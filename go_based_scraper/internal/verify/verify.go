// Package verify re-extracts submission deadlines for upcoming conferences and
// applies any validated change, announcing real moves to the Telegram channel.
// It mirrors scraper/verifier (process + diff + persist).
package verify

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"confnotifier/internal/conf"
	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// VerifyWindowDays is how far ahead a conference is re-verified.
const VerifyWindowDays = 30

// Extractor re-extracts a conference page into a structured result.
type Extractor interface {
	Extract(ctx context.Context, url string) (string, error)
	ExtractConferences(ctx context.Context, pageText, sourceURL string, previous map[string]any, now time.Time, client *extract.Client) (extract.ExtractResult, error)
}

// Notifier posts a deadline-change message.
type Notifier interface {
	SendPlain(ctx context.Context, text string) (int, error)
}

// Verifier re-checks upcoming conferences.
type Verifier struct {
	pool     *store.Pool
	extract  Extractor
	notifier Notifier
	client   *extract.Client
	nowf     func() time.Time
	moved    func(ctx context.Context, name string) ([]string, error)
}

// New builds a Verifier.
func New(p *store.Pool, ext Extractor, nf Notifier, client *extract.Client) *Verifier {
	return &Verifier{pool: p, extract: ext, notifier: nf, client: client, nowf: time.Now,
		moved: func(ctx context.Context, name string) ([]string, error) {
			return store.LoadURLsByHostName(ctx, p, name)
		}}
}

// Run re-extracts deadlines for upcoming conferences and applies validated
// changes. Returns the number of deadline-change notifications sent.
func (v *Verifier) Run(ctx context.Context) (int, error) {
	rows, err := store.LoadVerificationRows(ctx, v.pool, VerifyWindowDays)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		_ = store.MarkVerificationDone(ctx, v.pool)
		return 0, nil
	}
	sent := 0
	for i := range rows {
		n, err := v.processRow(ctx, rows[i])
		sent += n
		if err != nil {
			fmt.Printf("deadline_verification: error processing %s: %v\n", rows[i].Website, err)
		}
	}
	_ = store.MarkVerificationDone(ctx, v.pool)
	return sent, nil
}

func (v *Verifier) now() time.Time { return v.nowf() }

func (v *Verifier) processRow(ctx context.Context, row store.VerificationRow) (int, error) {
	stored := storedMap(row)
	result, usedURL, err := v.reExtract(ctx, row, stored)
	if err != nil || result == nil {
		fmt.Printf("deadline_verification: could not re-extract %s (raw_source=%q, website=%q) — "+
			"deadline changes may be missed, will retry next run\n", row.Title, row.RawSource, row.Website)
		return 0, nil
	}
	if moved := usedURL != row.Website && usedURL != row.RawSource; moved {
		fmt.Printf("deadline_verification: %s moved from %s to %s\n", row.Title, row.Website, usedURL)
		if err := store.MoveConferenceWebsite(ctx, v.pool, row.ID, usedURL); err != nil {
			fmt.Printf("deadline_verification: %v\n", err)
		}
	} else if usedURL != row.Website {
		fmt.Printf("deadline_verification: re-extracted %s via %s\n", row.Title, usedURL)
	}
	if lost, had := deadlinesLost(stored, result); lost {
		fmt.Printf("deadline_verification: %s — extraction found NO deadlines while the DB has %d; "+
			"the page may have been restructured — check manually\n", row.Title, had)
	}
	updates, changes := diffDeadlines(result, stored, usedURL)
	if len(updates) == 0 {
		fmt.Printf("deadline_verification: %s — no change\n", row.Website)
		return 0, nil
	}
	sent := 0
	for _, u := range updates {
		if err := store.ApplyDeadlineUpdate(ctx, v.pool, row.ID, u.typ, u.date, u.label); err != nil {
			return sent, err
		}
	}
	if len(changes) > 0 && v.notifier != nil {
		msg := buildChangeMessage(row.Title, usedURL, changes)
		if _, err := v.notifier.SendPlain(ctx, msg); err == nil {
			sent++
		}
	}
	return sent, nil
}

// reExtract tries raw_source before website: raw_source is the page we
// actually scraped, while website is the URL the model reported and is often a
// landing page without dates. The first result that is a conference wins, so an
// inconclusive or failing first URL does not hide a real extraction on the
// second. Mirrors scraper/verifier/extract._re_extract.
func (v *Verifier) reExtract(ctx context.Context, row store.VerificationRow, stored map[string]any) (extract.ExtractResult, string, error) {
	var firstErr error
	for _, url := range candidateURLs(row.RawSource, row.Website) {
		text, err := v.extract.Extract(ctx, url)
		if err != nil {
			firstErr = orErr(firstErr, err)
			fmt.Printf("deadline_verification: extraction error for %s: %v\n", url, err)
			continue
		}
		result, err := v.extract.ExtractConferences(ctx, text, url, stored, v.now(), v.client)
		if err != nil {
			firstErr = orErr(firstErr, err)
			fmt.Printf("deadline_verification: extraction error for %s: %v\n", url, err)
			continue
		}
		if isConference(result) {
			return result, url, nil
		}
		fmt.Printf("deadline_verification: inconclusive re-extraction at %s\n", url)
	}
	// Both known addresses are dead: the site may have moved to another host
	// under the same name (icfmucc.netlify.app -> icfmucc.iiuc.ac.bd).
	for _, url := range v.movedURLs(ctx, row) {
		text, err := v.extract.Extract(ctx, url)
		if err != nil {
			continue
		}
		result, err := v.extract.ExtractConferences(ctx, text, url, stored, v.now(), v.client)
		if err == nil && isConference(result) && sameEdition(row, result) {
			return result, url, nil
		}
	}
	return nil, "", firstErr
}

// movedURLs lists links seen on other hosts whose first label is this
// conference's name.
func (v *Verifier) movedURLs(ctx context.Context, row store.VerificationRow) []string {
	name := siteName(row)
	if name == "" || v.moved == nil {
		return nil
	}
	urls, err := v.moved(ctx, name)
	if err != nil {
		fmt.Printf("deadline_verification: %v\n", err)
	}
	out := urls[:0]
	for _, u := range urls {
		if conf.CanonicalURL(u) != conf.CanonicalURL(row.Website) && conf.CanonicalURL(u) != conf.CanonicalURL(row.RawSource) {
			out = append(out, u)
		}
	}
	return out
}

// siteName is the first label of the website's host when the title names it
// too, so generic hosts (conference.x.edu, cse.x.edu) never match.
func siteName(row store.VerificationRow) string {
	u, err := url.Parse(row.Website)
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."), ".")
	if len(name) < 4 || name == "conference" || !strings.Contains(strings.ToLower(row.Title), name) {
		return ""
	}
	return name
}

// sameEdition reports whether the page is about the stored edition's year.
func sameEdition(row store.VerificationRow, result extract.ExtractResult) bool {
	start := conf.CoerceDate(result["date_start"])
	return row.DateStart != nil && !start.IsZero() && start.Year() == conf.CoerceDate(*row.DateStart).Year()
}

// candidateURLs returns the usable http(s) URLs in priority order, without
// duplicates. A missing or non-http raw_source simply drops out.
func candidateURLs(urls ...string) []string {
	out := make([]string, 0, len(urls))
	seen := map[string]bool{}
	for _, u := range urls {
		if u == "" || seen[u] || !isHTTPURL(u) {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}

// isHTTPURL reports whether raw looks like an absolute http(s) URL.
func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func isConference(result extract.ExtractResult) bool {
	ok, _ := result["is_conference"].(bool)
	return ok
}

func orErr(first, next error) error {
	if first != nil {
		return first
	}
	return next
}

// deadlineUpdate is one validated field change.
type deadlineUpdate struct {
	typ   string
	date  string
	label string
}

// deadlineChange is a {old, new, label} move worth announcing.
type deadlineChange struct {
	old   string
	new   string
	label string
}
