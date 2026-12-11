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
