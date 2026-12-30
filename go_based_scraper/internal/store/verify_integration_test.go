//go:build integration

package store

import (
	"context"
	"testing"
	"time"
)

// Every conference in the daily digest must be opened again by the recheck, and
// one whose deadline just passed too, since extensions often come late.
func TestRecheckCoversDigest(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	defer p.Close()
	day := func(n int) any { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	want := map[string]bool{}
	for _, c := range []struct {
		name                       string
		start, abstract, fullPaper any
		recheck                    bool
	}{
		{"due today", day(60), day(0), nil, true},
		{"due in 30 days", day(90), nil, day(30), true},
		{"no conference date", nil, day(10), nil, true},
		{"starts today", day(0), nil, day(1), true},
		{"passed 30 days ago", day(60), day(-30), nil, true},
		{"passed 31 days ago", day(60), day(-31), nil, false},
		{"due in 31 days", day(90), day(31), nil, false},
		{"passed and started", day(-1), day(-20), nil, false},
	} {
		site := "https://covers.example/" + c.name
		res, err := SaveConference(ctx, p, map[string]any{"title": c.name, "website": site,
			"date_start": c.start, "abstract_deadline": c.abstract, "full_paper_deadline": c.fullPaper}, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			q, err := NewPool(context.Background())
			if err == nil {
				_, _ = q.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", res.ConfID)
				q.Close()
			}
		})
		want[site] = c.recheck
	}
	rows, err := LoadVerificationRows(ctx, p, 30)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, r := range rows {
		got[r.Website] = true
	}
	for site, recheck := range want {
		if got[site] != recheck {
			t.Errorf("%s: rechecked = %v, want %v", site, got[site], recheck)
		}
	}
	digest, err := LoadReminderRows(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range digest {
		if !got[d.Website] {
			t.Errorf("%s is in the daily digest but is not rechecked", d.Website)
		}
	}
}
