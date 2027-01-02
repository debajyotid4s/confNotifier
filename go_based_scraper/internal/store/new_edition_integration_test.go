//go:build integration

package store

import (
	"context"
	"testing"
)

// Two editions live under one website, each with its own number and dates, also
// after the index is read from the database again.
func TestNewEditionKeepsTheOldOne(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close) // after the rows are removed
	old := numberedConference(t, p, "icedit")
	old["full_paper_deadline"] = "2027-01-15"
	first := saveTestConference(t, p, old)
	next := map[string]any{"title": "ICEDIT 2028", "website": old["website"], "full_paper_deadline": "2027-11-01"}

	load := func() *ConferenceIndex {
		t.Helper()
		index, err := LoadConferenceIndex(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return index
	}
	has := func(c map[string]any) bool {
		return load().HasEdition(confStr(c, "title"), confStr(c, "date_start"), confStr(c, "website"), []any{c["full_paper_deadline"]})
	}
	if !has(old) || has(next) {
		t.Fatalf("before the save: old edition saved %v, next edition saved %v", has(old), has(next))
	}
	// The next edition is not taken for the saved one, so it is saved as a new one.
	if id := load().FindByIdentityArgs("ICEDIT 2028", "", confStr(next, "website"), []any{"2027-11-01"}); id != 0 {
		t.Fatalf("the next edition would be merged into conference %d", id)
	}
	if second := saveTestConference(t, p, next); second != first+1 {
		t.Errorf("number %d, want %d", second, first+1)
	}
	if !has(old) || !has(next) {
		t.Errorf("after the save: old edition saved %v, next edition saved %v", has(old), has(next))
	}
	var title, start, deadline string
	if err := p.QueryRow(ctx, "SELECT title, date_start::text, full_paper_deadline::text FROM conferences WHERE id = $1", first).
		Scan(&title, &start, &deadline); err != nil {
		t.Fatal(err)
	}
	if title != "ICEDIT 2027" || start != "2027-05-01" || deadline != "2027-01-15" {
		t.Errorf("the old edition changed: %s, %s, %s", title, start, deadline)
	}
	var code string
	if err := p.QueryRow(ctx, "SELECT code FROM conferences WHERE id = $1", first+1).Scan(&code); err != nil || code[:12] != "icedit:2028:" {
		t.Errorf("code %q, want icedit:2028:…, %v", code, err)
	}
}
