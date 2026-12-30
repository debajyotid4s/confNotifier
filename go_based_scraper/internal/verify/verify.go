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

// maxWeekly bounds how many conferences of the weekly check are opened per recheck,
// so they never use up the model quota the tracked ones need.
const maxWeekly = 5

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
	checked  int // conferences whose page was read this run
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
	sent := 0
	v.checked = 0
	for i := range rows {
		n, err := v.processRow(ctx, rows[i])
		sent += n
		if err != nil {
			fmt.Printf("deadline_verification: error processing %s: %v\n", rows[i].Website, err)
		}
	}
	tracked := v.checked
	weekly, err := store.LoadWeeklyRows(ctx, v.pool, maxWeekly)
	if err != nil {
		fmt.Printf("deadline_verification: %v\n", err)
	}
	for i := range weekly {
		n, err := v.processRow(ctx, weekly[i])
		sent += n
		if err != nil {
			fmt.Printf("deadline_verification: error processing %s: %v\n", weekly[i].Website, err)
		}
	}
	if tracked == 0 && len(rows) > 0 {
		// Every page or the model failed: leave it unstamped, so the next run tries
		// again instead of waiting out the interval.
		fmt.Printf("deadline_verification: none of %d conference(s) could be checked, trying again next run\n", len(rows))
		return sent, nil
	}
	fmt.Printf("deadline_verification: checked %d of %d tracked conference(s), %d in the weekly check\n", tracked, len(rows), len(weekly))
	_ = store.MarkVerificationDone(ctx, v.pool)
	return sent, nil
}

func (v *Verifier) now() time.Time { return v.nowf() }

// processRow opens one conference and stores what its page says now. A moved deadline
// is announced while it is open. A first deadline is only saved: the announcement of
// a new conference and the daily digest pick it up.
func (v *Verifier) processRow(ctx context.Context, row store.VerificationRow) (int, error) {
	stored := storedMap(row)
	result, usedURL, err := v.reExtract(ctx, row, stored)
	if err != nil || result == nil {
		fmt.Printf("deadline_verification: could not re-extract %s (raw_source=%q, website=%q) — "+
			"deadline changes may be missed, will retry next run\n", row.Title, row.RawSource, row.Website)
		if err == nil {
			// The page was read and is of no use: a weekly check waits its week.
			return 0, store.MarkDeadlineChecked(ctx, v.pool, row.ID)
		}
		return 0, nil
	}
	v.checked++
	if err := store.MarkDeadlineChecked(ctx, v.pool, row.ID); err != nil {
		return 0, err
	}
	if err := v.updateDates(ctx, &row, result); err != nil {
		return 0, err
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
	if len(updates) == 0 && len(stored) == 0 {
		fmt.Printf("deadline_verification: %s — no deadline announced yet, looking again in a week\n", row.Website)
		return 0, nil
	}
	if len(updates) == 0 {
		fmt.Printf("deadline_verification: %s — no change\n", row.Website)
		return 0, nil
	}
	sent := 0
	for _, u := range updates {
		if err := store.ApplyDeadlineUpdate(ctx, v.pool, row.ID, u.typ, u.date, u.label); err != nil {
			return sent, err
		}
		if stored[u.typ] == nil {
			fmt.Printf("deadline_verification: %s — first deadline found: %s %s\n", usedURL, u.label, u.date)
		}
	}
	open := stillOpen(changes, v.now())
	if len(open) < len(changes) {
		fmt.Printf("deadline_verification: %s — new deadline already passed, saved but not announced\n", usedURL)
	}
	if len(open) > 0 && v.notifier != nil {
		msg := changeMessage(row.Title, usedURL, open)
		if _, err := v.notifier.SendPlain(ctx, msg); err != nil {
			fmt.Printf("deadline_verification: %s — saved, but the post failed: %v\n", usedURL, err)
		} else {
			sent++
		}
	}
	return sent, nil
}

// updateDates stores the conference dates the page gives now, for a conference that
// was postponed or had none yet.
func (v *Verifier) updateDates(ctx context.Context, row *store.VerificationRow, result extract.ExtractResult) error {
	if result["date_start"] == nil {
		return nil
	}
	title, _ := result["title"].(string)
	changed, err := store.UpdateConferenceDates(ctx, v.pool, row.ID, title, result["date_start"], result["date_end"])
	if err != nil || !changed {
		return err
	}
	fmt.Printf("deadline_verification: %s — conference dates are now %v to %v\n", row.Title, result["date_start"], result["date_end"])
	if row.DateStart != nil && *row.DateStart != result["date_start"] && title != "" {
		row.Title = title
	}
	return nil
}

// reExtract reads the page the conference was found on (raw_source) and its website,
// and combines them: either may be a landing page without dates or a notice nobody
// updated. A failing or inconclusive page never hides the other one.
func (v *Verifier) reExtract(ctx context.Context, row store.VerificationRow, stored map[string]any) (extract.ExtractResult, string, error) {
	var firstErr error
	var merged extract.ExtractResult
	var usedURL string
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
		reason := untrusted(row, result, v.now())
		if reason != "" {
			fmt.Printf("deadline_verification: inconclusive re-extraction at %s (%s)\n", url, reason)
			continue
		}
		if row.DateStart != nil && !ownPage(row, url) {
			// A notice elsewhere may be out of date: it never changes known dates.
			result["date_start"], result["date_end"] = nil, nil
		}
		if merged == nil {
			merged, usedURL = result, url
		} else {
			usedURL = mergePage(merged, usedURL, result, url, v.now())
		}
	}
	if merged != nil {
		return merged, usedURL, nil
	}
	// Both known addresses are dead: the site may have moved to another host
	// under the same name (icfmucc.netlify.app -> icfmucc.iiuc.ac.bd). Only a known
	// start date can show that it is the same edition.
	if row.DateStart == nil {
		return nil, "", firstErr
	}
	for _, url := range v.movedURLs(ctx, row) {
		text, err := v.extract.Extract(ctx, url)
		if err != nil {
			continue
		}
		result, err := v.extract.ExtractConferences(ctx, text, url, stored, v.now(), v.client)
		if err == nil && untrusted(row, result, v.now()) == "" && result["date_start"] != nil {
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

// candidateURLs returns the usable http(s) URLs in priority order, without
// duplicates: the same page with and without "www." or a final slash is read once.
func candidateURLs(urls ...string) []string {
	out := make([]string, 0, len(urls))
	seen := map[string]bool{}
	for _, u := range urls {
		key := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "www."), "/")
		if u == "" || seen[key] || !isHTTPURL(u) {
			continue
		}
		seen[key] = true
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
