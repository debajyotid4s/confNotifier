// Integration tests for queueing, retry waits and moved conferences.
//go:build integration

package store

import (
	"context"
	"testing"
	"time"
)

func TestQueueKeepsRetryWait(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	const failed, due, fresh = "https://q-failed.example.org", "https://q-due.example.org", "https://q-new.example.org"
	drainURLs(ctx, p, failed, due, fresh)
	t.Cleanup(func() { drainURLs(ctx, p, failed, due, fresh) })
	for _, q := range []string{
		"INSERT INTO seen_links (url, status, retry_count, last_attempt_at) VALUES ('" + failed + "', 'failed_transient', 1, NOW() - INTERVAL '2 hours')",
		"INSERT INTO seen_links (url, status, retry_count, last_attempt_at) VALUES ('" + due + "', 'failed_transient', 1, NOW() - INTERVAL '30 hours')",
	} {
		if _, err := p.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := CountUnseen(ctx, p, []string{failed, fresh, fresh}); err != nil || n != 1 {
		t.Errorf("unseen = %d, %v, want 1", n, err)
	}
	if n, err := QueueNewLinks(ctx, p, []SeenLink{{URL: failed, Source: "x"}, {URL: fresh, Source: "x"}}); err != nil || n != 1 {
		t.Errorf("queued = %d, %v, want only the new link", n, err)
	}
	retry, waiting, err := LoadRetryableURLs(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	has := func(ls []SeenLink, u string) bool {
		for _, l := range ls {
			if l.URL == u {
				return true
			}
		}
		return false
	}
	if !has(retry, due) || has(retry, failed) || !has(waiting, failed) || has(waiting, due) {
		t.Errorf("retry = %v, waiting = %v", retry, waiting)
	}
}

func TestMovedConference(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	const old, moved = "https://icmoved.example.app", "https://icmoved.example.ac.bd/"
	drainURLs(ctx, p, moved)
	clean := func() { _, _ = p.Exec(ctx, "DELETE FROM conferences WHERE website IN ($1, $2)", old, moved) }
	clean()
	t.Cleanup(func() { clean(); drainURLs(ctx, p, moved) })
	if _, err := p.Exec(ctx, "INSERT INTO seen_links (url, status) VALUES ($1, 'extracted')", moved); err != nil {
		t.Fatal(err)
	}
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	id := saveTestConference(t, p, map[string]any{
		"title": "ICMOVED", "website": old, "date_start": day(20), "abstract_deadline": day(-5),
	})
	rows, err := LoadVerificationRows(ctx, p, 30) // raw_source is NULL here
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		found = found || r.ID == id && r.DateStart != nil
	}
	if !found {
		t.Error("a conference five days after its deadline is not rechecked")
	}
	urls, err := LoadURLsByHostName(ctx, p, "icmoved")
	if err != nil || len(urls) != 1 || urls[0] != moved {
		t.Fatalf("links = %v, %v", urls, err)
	}
	if err := MoveConferenceWebsite(ctx, p, id, moved); err != nil {
		t.Fatal(err)
	}
	var site string
	if err := p.QueryRow(ctx, "SELECT website FROM conferences WHERE id = $1", id).Scan(&site); err != nil || site != moved {
		t.Errorf("website = %q, %v", site, err)
	}
}
