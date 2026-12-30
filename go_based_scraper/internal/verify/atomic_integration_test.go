//go:build integration

package verify

import (
	"context"
	"os"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// TestRecheckSavesEverythingOrNothing: a postponed conference has new dates, a new
// address and a new deadline. When the last write fails, none of the others may stay,
// nothing is posted, and the conference is not marked as checked, so the next run
// repairs it instead of the one a week later.
func TestRecheckSavesEverythingOrNothing(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := p.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	const site = "https://atomic.example/"
	res, err := store.SaveConference(ctx, p, map[string]any{"title": "Atomic Conf", "website": site, "raw_source": site,
		"date_start": day(40), "full_paper_deadline": day(5)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec("DELETE FROM conferences WHERE id = $1", res.ConfID) })
	poster := &fakePoster{}
	recheck := func() error {
		t.Helper()
		rows, err := store.LoadVerificationRows(ctx, p, VerifyWindowDays)
		if err != nil {
			t.Fatal(err)
		}
		v := New(p, &fakeExtractor{byURL: map[string]extract.ExtractResult{site: {
			"is_conference": true, "confidence": 0.9, "title": "Atomic Conf", "date_start": day(70),
			"full_paper_deadline": day(25), "full_paper_deadline_label": "Full Paper",
		}}}, poster, nil)
		for _, row := range rows {
			if row.ID == res.ConfID {
				_, err := v.processRow(ctx, row)
				return err
			}
		}
		t.Fatal("conference not picked for the recheck")
		return nil
	}
	state := func() (start, deadline string, checked bool) {
		t.Helper()
		if err := p.QueryRow(ctx, "SELECT date_start::text, full_paper_deadline::text, deadline_last_verified IS NOT NULL "+
			"FROM conferences WHERE id = $1", res.ConfID).Scan(&start, &deadline, &checked); err != nil {
			t.Fatal(err)
		}
		return
	}

	exec("CREATE OR REPLACE FUNCTION test_break_dl() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'broken'; END $$")
	exec("CREATE TRIGGER test_break_dl BEFORE INSERT OR UPDATE ON conference_deadlines FOR EACH ROW EXECUTE FUNCTION test_break_dl()")
	failed := recheck()
	exec("DROP TRIGGER test_break_dl ON conference_deadlines")
	if failed == nil {
		t.Error("want an error")
	}
	if start, deadline, checked := state(); start != day(40) || deadline != day(5) || checked || len(poster.posts) != 0 {
		t.Errorf("after the failure: start %s, deadline %s, checked %v, %d posts; want nothing changed", start, deadline, checked, len(poster.posts))
	}
	if err := recheck(); err != nil {
		t.Fatal(err)
	}
	if start, deadline, checked := state(); start != day(70) || deadline != day(25) || !checked || len(poster.posts) != 1 {
		t.Errorf("next run: start %s, deadline %s, checked %v, %d posts", start, deadline, checked, len(poster.posts))
	}
}
