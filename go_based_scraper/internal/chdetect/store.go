// SQL for the change detector: classification history and previous links.
package chdetect

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"confnotifier/internal/store"
)

// ClassificationDue returns the subset of domains whose last triage is older
// than ClassifyIntervalHours (or never triaged). It mirrors
// scraper/change_detector/queries.py::_classification_due.
//
// A domain missing from domain_stats counts as due.
func ClassificationDue(ctx context.Context, p *store.Pool, domains []string, now time.Time) (map[string]bool, error) {
	due := map[string]bool{}
	if len(domains) == 0 {
		return due, nil
	}
	placeholders := make([]string, len(domains))
	args := make([]any, len(domains))
	for i, d := range domains {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = d
	}
	q := `SELECT domain, last_classified_at FROM domain_stats WHERE domain IN (` +
		strings.Join(placeholders, ",") + `)`
	rows, err := p.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("load classifications: %w", err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var domain string
		var lastAt *time.Time
		if err := rows.Scan(&domain, &lastAt); err != nil {
			return nil, fmt.Errorf("scan classification: %w", err)
		}
		if lastAt == nil {
			seen[domain] = true
			continue
		}
		seen[domain] = now.Sub(lastAt.UTC()).Hours() >= ClassifyIntervalHours
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, d := range domains {
		if seen[d] || !ok(seen, d) {
			due[d] = true
		}
	}
	return due, nil
}

func ok(m map[string]bool, k string) bool { _, found := m[k]; return found }

// PrevLinks returns the conference links this domain produced before, newest
// first, filtered in SQL like Python's _prev_links.
func PrevLinks(ctx context.Context, p *store.Pool, domain string, limit int) []string {
	q := `SELECT url FROM seen_links WHERE source = 'homepage'
	      AND (url LIKE $1 OR url LIKE $2) ORDER BY first_seen DESC LIMIT $3`
	rows, err := p.Query(ctx, q, "%//"+domain+"/%", "%."+domain+"/%", limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err == nil {
			out = append(out, u)
		}
	}
	return out
}

// MarkClassified records the triage outcome and its timestamp.
func MarkClassified(ctx context.Context, p *store.Pool, domain string, v Verdict) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = p.Exec(ctx,
		`UPDATE domain_stats SET last_classification = $1, last_classified_at = NOW() WHERE domain = $2`,
		string(raw), domain)
	return err
}

// ResetBaseline stops flagging a domain that is simply between editions.
func ResetBaseline(ctx context.Context, p *store.Pool, domain string) error {
	_, err := p.Exec(ctx,
		`UPDATE domain_stats SET baseline_links = 0, consecutive_zero = 0, history = '[]' WHERE domain = $1`,
		domain)
	return err
}

// LastAlerted returns when the domain was last alerted, or the zero time.
func LastAlerted(ctx context.Context, p *store.Pool, domain string) (time.Time, error) {
	var lastAt *time.Time
	err := p.QueryRow(ctx,
		`SELECT last_alerted_at FROM domain_stats WHERE domain = $1`, domain).Scan(&lastAt)
	if err != nil {
		return time.Time{}, err
	}
	if lastAt == nil {
		return time.Time{}, nil
	}
	return lastAt.UTC(), nil
}

// MarkAlerted stamps the alert time so the alert is throttled.
func MarkAlerted(ctx context.Context, p *store.Pool, domain string) error {
	_, err := p.Exec(ctx, `UPDATE domain_stats SET last_alerted_at = NOW() WHERE domain = $1`, domain)
	return err
}
