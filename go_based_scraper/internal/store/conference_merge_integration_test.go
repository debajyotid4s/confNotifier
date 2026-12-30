//go:build integration

package store

import (
	"context"
	"testing"
)

// TestSaveConferenceEditionMerge proves that SaveConference with an existingID
// merges into that row (COALESCE, no duplicate) instead of upserting.
func TestSaveConferenceEditionMerge(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	defer p.Close()

	conf := map[string]any{
		"title": "MergeTest Conf", "website": "https://merge.example/2027",
		"date_start": "2027-05-01", "city": "OldCity", "description": "old desc",
		"abstract_deadline": map[string]any{"date": "2027-01-01"},
	}
	res, err := SaveConference(ctx, p, conf, 0)
	if err != nil || !res.Success || res.ConfID == 0 {
		t.Fatalf("initial save: %v %+v", err, res)
	}
	id := res.ConfID
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", id) })

	merge := map[string]any{
		"title": "MergeTest Conf", "website": "https://merge.example/NEW",
		"date_start": "2027-05-01", "city": "NewCity", "description": "",
		"abstract_deadline": map[string]any{"date": "2027-02-02"},
	}
	mres, err := SaveConference(ctx, p, merge, id)
	if err != nil || !mres.Success || mres.ConfID != id {
		t.Fatalf("merge save: err=%v res=%+v", err, mres)
	}
	var city, desc string
	var dl *string
	if err := p.QueryRow(ctx,
		"SELECT city, COALESCE(description,''), abstract_deadline::text FROM conferences WHERE id=$1", id).
		Scan(&city, &desc, &dl); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if city != "NewCity" {
		t.Errorf("city=%q want NewCity", city)
	}
	if desc != "old desc" {
		t.Errorf("description=%q want 'old desc' (COALESCE kept)", desc)
	}
	if dl == nil || *dl != "2027-02-02" {
		t.Errorf("abstract_deadline=%v want 2027-02-02", dl)
	}
	var n int
	_ = p.QueryRow(ctx, "SELECT count(*) FROM conferences WHERE title='MergeTest Conf'").Scan(&n)
	if n != 1 {
		t.Errorf("row count=%d want 1 (no duplicate)", n)
	}
}

// A second page still quoting the date from before an extension must not undo
// it, whichever way the conference is saved; a later date is kept with its
// origin.
func TestSaveNeverMovesDeadlineBack(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	defer p.Close()
	save := func(date string, existing int) int {
		t.Helper()
		res, err := SaveConference(ctx, p, map[string]any{
			"title": "BackTest Conf", "website": "https://back.example/2027",
			"date_start": "2027-05-01", "abstract_deadline": date,
		}, existing)
		if err != nil || !res.Success {
			t.Fatalf("save %s: %v %+v", date, err, res)
		}
		return res.ConfID
	}
	id := save("2027-02-10", 0)
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", id) })
	check := func(step, want, wantPrev string) {
		t.Helper()
		wide, prev := wideDeadline(t, ctx, p, id, "abstract")
		child, _, _ := childDeadline(t, ctx, p, id, "abstract")
		if deref(wide) != want || deref(child) != want || deref(prev) != wantPrev {
			t.Errorf("%s: wide=%s child=%s previous=%q, want %s from %q", step, deref(wide), deref(child), deref(prev), want, wantPrev)
		}
	}
	save("2027-01-10", id)
	check("merge of an old date", "2027-02-10", "")
	save("2027-01-10", 0)
	check("upsert of an old date", "2027-02-10", "")
	save("2027-03-10", id)
	check("merge of an extension", "2027-03-10", "2027-02-10")

	stored, err := StoredSubmissionDeadlines(ctx, p, "https://another.example", id)
	if err != nil || stored["abstract"] != "2027-03-10" {
		t.Errorf("stored deadlines by id = %v (%v)", stored, err)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
