// Integration tests for the visited-link years and the source state times.
//go:build integration

package store

import (
	"context"
	"testing"
)

func TestLoadVisitedYears(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	const announced, junk, open = "https://visited-a.example.org", "https://visited-b.example.org", "https://visited-c.example.org"
	drainURLs(ctx, p, announced, junk, open)
	t.Cleanup(func() {
		drainURLs(ctx, p, announced, junk, open)
		_, _ = p.Exec(ctx, "DELETE FROM conferences WHERE website = $1", announced)
	})
	for _, q := range []string{
		"INSERT INTO seen_links (url, status, first_seen) VALUES ('" + announced + "', 'extracted', '2025-11-02')",
		"INSERT INTO seen_links (url, status, first_seen) VALUES ('" + junk + "', 'not_conference', '2026-03-01')",
		"INSERT INTO seen_links (url, status, first_seen) VALUES ('" + open + "', 'pending', '2026-03-01')",
	} {
		if _, err := p.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	saveTestConference(t, p, map[string]any{"title": "QPAIN 2026", "website": announced, "date_start": "2026-04-10"})
	got, err := LoadVisitedYears(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if got[announced] != 2026 || got[junk] != 2026 {
		t.Errorf("years = %d, %d, want 2026, 2026", got[announced], got[junk])
	}
	if _, ok := got[open]; ok {
		t.Error("an undecided link counts as visited")
	}
}

func TestSourceStateKeepsLastAttempt(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	const name = "resting.example.edu"
	t.Cleanup(func() { _, _ = p.Exec(ctx, "DELETE FROM source_state WHERE name = $1", name) })
	if _, err := UpsertSourceStates(ctx, p, [][]any{{name, nil, nil, 3}}); err != nil {
		t.Fatal(err)
	}
	states, err := LoadSourceStates(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range states {
		if s.Name == name {
			if s.UpdatedAt.IsZero() || s.ConsecutiveFail != 3 {
				t.Errorf("state = %+v", s)
			}
			return
		}
	}
	t.Error("state not loaded")
}
