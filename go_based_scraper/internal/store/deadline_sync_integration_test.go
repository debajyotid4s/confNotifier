//go:build integration

package store

import (
	"context"
	"testing"
)

// childDeadline reads one conference_deadlines row back.
func childDeadline(t *testing.T, ctx context.Context, p *Pool, id int, typ string) (date, label, prev *string) {
	t.Helper()
	err := p.QueryRow(ctx,
		"SELECT deadline::text, deadline_label, deadline_previous::text "+
			"FROM conference_deadlines WHERE conference_id=$1 AND type=$2", id, typ).
		Scan(&date, &label, &prev)
	if err != nil {
		t.Fatalf("read child deadline %d/%s: %v", id, typ, err)
	}
	return date, label, prev
}

// wideDeadline reads the wide column pair back.
func wideDeadline(t *testing.T, ctx context.Context, p *Pool, id int, typ string) (date, prev *string) {
	t.Helper()
	err := p.QueryRow(ctx,
		"SELECT "+typ+"_deadline::text, "+typ+"_deadline_previous::text "+
			"FROM conferences WHERE id=$1", id).Scan(&date, &prev)
	if err != nil {
		t.Fatalf("read wide deadline %d/%s: %v", id, typ, err)
	}
	return date, prev
}

// TestSaveConferenceSyncsChildRows: a save writes the child row the API reads
// first, so a new deadline is not invisible to clients.
func TestSaveConferenceSyncsChildRows(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close)

	conf := map[string]any{
		"title": "SyncTest Conf", "website": "https://sync.example/2027",
		"date_start": "2027-05-01", "abstract_deadline": map[string]any{"date": "2027-01-15"},
		"abstract_deadline_label": "Abstract deadline",
	}
	res, err := SaveConference(ctx, p, conf, 0)
	if err != nil || !res.Success || res.ConfID == 0 {
		t.Fatalf("save: err=%v res=%+v", err, res)
	}
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", res.ConfID) })

	date, label, prev := childDeadline(t, ctx, p, res.ConfID, "abstract")
	if date == nil || *date != "2027-01-15" {
		t.Errorf("child deadline=%v want 2027-01-15", date)
	}
	if label == nil || *label != "Abstract deadline" {
		t.Errorf("child label=%v want 'Abstract deadline'", label)
	}
	if prev != nil {
		t.Errorf("child previous=%v want NULL on first save", prev)
	}
}

// TestSaveConferenceExtensionUpdatesBothStores is the P0 regression: an
// extension must move the child row too, or the API keeps serving the old date.
func TestSaveConferenceExtensionUpdatesBothStores(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close)

	base := map[string]any{
		"title": "ExtTest Conf", "website": "https://ext.example/2027",
		"date_start": "2027-06-01", "abstract_deadline": map[string]any{"date": "2027-01-01"},
	}
	res, err := SaveConference(ctx, p, base, 0)
	if err != nil || !res.Success {
		t.Fatalf("initial save: err=%v res=%+v", err, res)
	}
	id := res.ConfID
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", id) })

	extended := map[string]any{
		"title": "ExtTest Conf", "website": "https://ext.example/2027",
		"date_start": "2027-06-01", "abstract_deadline": map[string]any{"date": "2027-02-28"},
	}
	if res2, err := SaveConference(ctx, p, extended, 0); err != nil || !res2.Success || res2.ConfID != id {
		t.Fatalf("extension save: err=%v res=%+v", err, res2)
	}

	wide, widePrev := wideDeadline(t, ctx, p, id, "abstract")
	child, _, childPrev := childDeadline(t, ctx, p, id, "abstract")
	if wide == nil || *wide != "2027-02-28" {
		t.Errorf("wide deadline=%v want 2027-02-28", wide)
	}
	if child == nil || *child != "2027-02-28" {
		t.Errorf("child deadline=%v want 2027-02-28 (API reads this first)", child)
	}
	if widePrev == nil || *widePrev != "2027-01-01" {
		t.Errorf("wide previous=%v want 2027-01-01", widePrev)
	}
	if childPrev == nil || *childPrev != "2027-01-01" {
		t.Errorf("child previous=%v want 2027-01-01", childPrev)
	}
}

// TestSaveConferenceThinResaveKeepsDeadline: a re-extraction with no deadline
// must not erase the stored one (COALESCE) in either representation.
func TestSaveConferenceThinResaveKeepsDeadline(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close)

	full := map[string]any{
		"title": "ThinTest Conf", "website": "https://thin.example/2027",
		"date_start": "2027-07-01", "abstract_deadline": map[string]any{"date": "2027-03-03"},
	}
	res, err := SaveConference(ctx, p, full, 0)
	if err != nil || !res.Success {
		t.Fatalf("initial save: err=%v res=%+v", err, res)
	}
	id := res.ConfID
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", id) })

	thin := map[string]any{
		"title": "ThinTest Conf", "website": "https://thin.example/2027",
		"date_start": "2027-07-01",
	}
	if _, err := SaveConference(ctx, p, thin, 0); err != nil {
		t.Fatalf("thin save: %v", err)
	}
	wide, _ := wideDeadline(t, ctx, p, id, "abstract")
	child, _, _ := childDeadline(t, ctx, p, id, "abstract")
	if wide == nil || *wide != "2027-03-03" {
		t.Errorf("wide deadline=%v want 2027-03-03", wide)
	}
	if child == nil || *child != "2027-03-03" {
		t.Errorf("child deadline=%v want 2027-03-03", child)
	}
}

// TestApplyDeadlineUpdateSyncsBothAndKeepsFirstPrevious: the verifier's write
// must reach the child row and must not overwrite the original previous date
// on a second extension.
func TestApplyDeadlineUpdateSyncsBothAndKeepsFirstPrevious(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close)

	conf := map[string]any{
		"title": "VerifyTest Conf", "website": "https://verify.example/2027",
		"date_start": "2027-08-01", "abstract_deadline": map[string]any{"date": "2027-01-01"},
	}
	res, err := SaveConference(ctx, p, conf, 0)
	if err != nil || !res.Success {
		t.Fatalf("save: err=%v res=%+v", err, res)
	}
	id := res.ConfID
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", id) })

	if err := ApplyDeadlineUpdate(ctx, p, id, "abstract", "2027-02-02", "Abstract"); err != nil {
		t.Fatalf("first update: %v", err)
	}
	if err := ApplyDeadlineUpdate(ctx, p, id, "abstract", "2027-03-03", "Abstract"); err != nil {
		t.Fatalf("second update: %v", err)
	}

	wide, widePrev := wideDeadline(t, ctx, p, id, "abstract")
	child, label, childPrev := childDeadline(t, ctx, p, id, "abstract")
	if wide == nil || *wide != "2027-03-03" || child == nil || *child != "2027-03-03" {
		t.Errorf("wide=%v child=%v want 2027-03-03 in both", wide, child)
	}
	if label == nil || *label != "Abstract" {
		t.Errorf("child label=%v want Abstract", label)
	}
	if widePrev == nil || *widePrev != "2027-01-01" {
		t.Errorf("wide previous=%v want 2027-01-01 (first value, not 2027-02-02)", widePrev)
	}
	if childPrev == nil || *childPrev != "2027-01-01" {
		t.Errorf("child previous=%v want 2027-01-01", childPrev)
	}
	var verified *string
	if err := p.QueryRow(ctx, "SELECT deadline_last_verified::text FROM conferences WHERE id=$1", id).Scan(&verified); err != nil {
		t.Fatalf("read deadline_last_verified: %v", err)
	}
	if verified == nil {
		t.Error("deadline_last_verified not stamped")
	}
}
