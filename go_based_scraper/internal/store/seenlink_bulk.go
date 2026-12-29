// Seen links bulk writes and retry logic.
package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// SaveSeenLinksBulk inserts many URLs in one round-trip.
func SaveSeenLinksBulk(ctx context.Context, p *Pool, rows []SeenLink) (int, error) {
	values := make([]SeenLink, 0, len(rows))
	for _, r := range rows {
		if r.URL != "" {
			values = append(values, r)
		}
	}
	if len(values) == 0 {
		return 0, nil
	}
	terms := sqlTerms(TerminalStatuses)
	var b strings.Builder
	b.WriteString("INSERT INTO seen_links (url, source, status) VALUES ")
	for i := range values {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(fmt.Sprintf("($%d, $%d, $%d)", i*3+1, i*3+2, i*3+3))
	}
	b.WriteString(" ON CONFLICT (url) DO UPDATE SET status = EXCLUDED.status, last_seen = NOW(), " +
		"leased_by = NULL, processing_at = NULL WHERE seen_links.status NOT IN ")
	b.WriteString(terms)
	args := make([]any, 0, len(values)*3)
	for _, r := range values {
		args = append(args, r.URL, r.Source, r.Status)
	}
	_, err := p.Exec(ctx, b.String(), args...)
	return len(values), err
}

// QueueNewLinks records discovered URLs as pending and returns how many were
// new. A URL already on record keeps its status: re-queueing a failed one would
// skip its backoff and its retry limit.
func QueueNewLinks(ctx context.Context, p *Pool, rows []SeenLink) (int, error) {
	urls, sources := make([]string, 0, len(rows)), make([]string, 0, len(rows))
	for _, r := range rows {
		if r.URL != "" {
			urls, sources = append(urls, r.URL), append(sources, r.Source)
		}
	}
	if len(urls) == 0 {
		return 0, nil
	}
	res, err := p.Exec(ctx, "INSERT INTO seen_links (url, source, status) "+
		"SELECT u, s, 'pending' FROM unnest($1::text[], $2::text[]) AS t(u, s) "+
		"ON CONFLICT (url) DO NOTHING", urls, sources)
	if err != nil {
		return 0, fmt.Errorf("queue new links: %w", err)
	}
	return int(res.RowsAffected()), nil
}

// CountUnseen returns how many of urls have no seen_links row.
func CountUnseen(ctx context.Context, p *Pool, urls []string) (int, error) {
	var n int
	err := p.QueryRow(ctx, "SELECT COUNT(DISTINCT u) FROM unnest($1::text[]) AS u "+
		"WHERE NOT EXISTS (SELECT 1 FROM seen_links WHERE url = u)", urls).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count unseen: %w", err)
	}
	return n, nil
}

// LoadRetryableURLs returns failed_transient URLs whose backoff has elapsed, and
// those still waiting for it.
func LoadRetryableURLs(ctx context.Context, p *Pool) (retryable, waiting []SeenLink, err error) {
	rows, err := p.Query(ctx,
		"SELECT url, COALESCE(retry_count, 0), last_attempt_at FROM seen_links WHERE status = 'failed_transient'")
	if err != nil {
		return nil, nil, fmt.Errorf("load retryable: %w", err)
	}
	defer rows.Close()
	var exhausted []string
	now := time.Now().UTC()
	for rows.Next() {
		var sl SeenLink
		var lastAttempt *time.Time
		if err := rows.Scan(&sl.URL, &sl.RetryCount, &lastAttempt); err != nil {
			return nil, nil, fmt.Errorf("scan retryable: %w", err)
		}
		if sl.RetryCount >= 3 {
			exhausted = append(exhausted, sl.URL)
			continue
		}
		if lastAttempt == nil {
			retryable = append(retryable, sl)
			continue
		}
		hours := now.Sub(*lastAttempt).Hours()
		if int(hours) >= retryBackoffHours[sl.RetryCount] {
			retryable = append(retryable, sl)
		} else {
			waiting = append(waiting, sl)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("scan retryable: %w", err)
	}
	if len(exhausted) > 0 {
		for _, u := range exhausted {
			_ = MarkURLStatus(ctx, p, u, "failed_permanent")
		}
	}
	return retryable, waiting, nil
}

// IncrementRetry counts one more attempt against a retryable URL.
func IncrementRetry(ctx context.Context, p *Pool, url string) error {
	_, err := p.Exec(ctx,
		"UPDATE seen_links SET retry_count = COALESCE(retry_count, 0) + 1, last_attempt_at = NOW() WHERE url = $1",
		url)
	return err
}
