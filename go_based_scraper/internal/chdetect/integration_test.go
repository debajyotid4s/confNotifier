//go:build integration

// Integration coverage for the change detector's SQL against the real schema.
package chdetect

import (
	"context"
	"os"
	"testing"
	"time"

	"confnotifier/internal/store"
)

func newPool(t *testing.T) *store.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	p, err := store.NewPool(context.Background())
	if err != nil {
		t.Skipf("no database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = p.Exec(context.Background(), `DELETE FROM domain_stats WHERE domain LIKE $1`, "chdetect.test%")
		p.Close()
	})
	return p
}

func seed(t *testing.T, p *store.Pool, domain string, baseline, zeros int, lastAt *time.Time) {
	t.Helper()
	_, err := p.Exec(context.Background(), `
		INSERT INTO domain_stats (domain, links_found, history, baseline_links, consecutive_zero, last_classified_at)
		VALUES ($1, 0, '[4,5,6]', $2, $3, $4)
		ON CONFLICT (domain) DO UPDATE SET baseline_links = EXCLUDED.baseline_links,
			consecutive_zero = EXCLUDED.consecutive_zero, last_classified_at = EXCLUDED.last_classified_at`,
		domain, baseline, zeros, lastAt)
	if err != nil {
		t.Fatalf("seed %s: %v", domain, err)
	}
}

func TestClassificationDue(t *testing.T) {
	ctx := context.Background()
	p := newPool(t)
	now := time.Now().UTC()

	seed(t, p, "chdetect.test.fresh", 5, 2, nil)                             // never triaged
	seed(t, p, "chdetect.test.old", 5, 2, pointer(now.Add(-48*time.Hour)))   // past the interval
	seed(t, p, "chdetect.test.recent", 5, 2, pointer(now.Add(-1*time.Hour))) // inside the interval

	due, err := ClassificationDue(ctx, p, []string{
		"chdetect.test.fresh", "chdetect.test.old", "chdetect.test.recent", "chdetect.test.missing",
	}, now)
	if err != nil {
		t.Fatalf("ClassificationDue: %v", err)
	}
	if !due["chdetect.test.fresh"] {
		t.Error("a never-triaged domain must be due")
	}
	if !due["chdetect.test.old"] {
		t.Error("a domain triaged 48h ago must be due")
	}
	if due["chdetect.test.recent"] {
		t.Error("a domain triaged 1h ago must not be due")
	}
	if !due["chdetect.test.missing"] {
		t.Error("a domain absent from domain_stats counts as due")
	}
}

func TestMarkClassifiedAndResetBaseline(t *testing.T) {
	ctx := context.Background()
	p := newPool(t)
	seed(t, p, "chdetect.test.mark", 5, 2, nil)

	v := Verdict{Verdict: "redesigned", Reason: "moved to a PDF", NewLinks: []string{"https://x.org/cfp"}}
	if err := MarkClassified(ctx, p, "chdetect.test.mark", v); err != nil {
		t.Fatalf("MarkClassified: %v", err)
	}
	var raw string
	var at *time.Time
	err := p.QueryRow(ctx, `SELECT last_classification, last_classified_at FROM domain_stats WHERE domain = $1`,
		"chdetect.test.mark").Scan(&raw, &at)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if at == nil {
		t.Error("last_classified_at was not stamped")
	}
	if !contains(raw, "redesigned") || !contains(raw, "PDF") {
		t.Errorf("stored classification %q does not carry the verdict", raw)
	}

	if err := ResetBaseline(ctx, p, "chdetect.test.mark"); err != nil {
		t.Fatalf("ResetBaseline: %v", err)
	}
	var baseline, zeros int
	var history string
	if err := p.QueryRow(ctx, `SELECT baseline_links, consecutive_zero, history FROM domain_stats WHERE domain = $1`,
		"chdetect.test.mark").Scan(&baseline, &zeros, &history); err != nil {
		t.Fatalf("read back after reset: %v", err)
	}
	if baseline != 0 || zeros != 0 || history != "[]" {
		t.Errorf("reset left baseline=%d zeros=%d history=%q", baseline, zeros, history)
	}
}

func TestAlertThrottle(t *testing.T) {
	ctx := context.Background()
	p := newPool(t)
	now := time.Now().UTC()

	seed(t, p, "chdetect.test.alert", 5, 2, nil)
	last, err := LastAlerted(ctx, p, "chdetect.test.alert")
	if err != nil {
		t.Fatalf("LastAlerted: %v", err)
	}
	if !last.IsZero() {
		t.Error("a fresh domain must have no alert time")
	}
	if err := MarkAlerted(ctx, p, "chdetect.test.alert"); err != nil {
		t.Fatalf("MarkAlerted: %v", err)
	}
	last, err = LastAlerted(ctx, p, "chdetect.test.alert")
	if err != nil || last.IsZero() {
		t.Fatalf("alert time not recorded: %v", err)
	}
	if now.Sub(last) > time.Minute {
		t.Error("alert time is not now")
	}
}

func TestPrevLinksFiltersByHost(t *testing.T) {
	ctx := context.Background()
	p := newPool(t)
	domain := "chdetect.test.links"
	_, err := p.Exec(ctx, `
		INSERT INTO seen_links (url, source, status) VALUES
		('https://sub.' || $1 || '/cfp', 'homepage', 'not_conference'),
		('https://other.org/cfp', 'homepage', 'not_conference')`, domain)
	if err != nil {
		t.Skipf("seen_links insert: %v", err)
	}
	got := PrevLinks(ctx, p, domain, 10)
	found := false
	for _, u := range got {
		if contains(u, domain) {
			found = true
		}
		if contains(u, "other.org") {
			t.Errorf("PrevLinks returned an unrelated host: %s", u)
		}
	}
	if !found {
		t.Error("PrevLinks did not return the domain's own link")
	}
}

func pointer[T any](v T) *T { return &v }

func contains(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
