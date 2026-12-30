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

// The weekly check opens every conference that has not started and has no open
// deadline, and one whose open deadline falls after the conference itself.
func TestWeeklyCheckSelection(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close)
	day := func(n int) any { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	want := map[string]bool{}
	for _, c := range []struct {
		name                       string
		start, abstract, fullPaper any
		checkedDaysAgo             int
		weekly                     bool
	}{
		{"no deadline yet", day(60), nil, nil, 8, true},
		{"no dates at all", nil, nil, nil, 8, true},
		{"deadline passed long ago", day(60), day(-50), day(-45), 8, true},
		{"abstract passed, full paper unknown", day(60), day(-50), nil, 8, true},
		{"deadline after the conference", day(-33), nil, day(111), 8, true},
		{"checked this week", day(60), nil, nil, 6, false},
		{"deadline open", day(90), day(-50), day(45), 8, false},
		{"due today", day(90), nil, day(0), 8, false},
		{"started", day(-1), day(-50), nil, 8, false},
		{"starts today", day(0), nil, nil, 8, false},
		{"no conference date, passed", nil, day(-50), nil, 8, true},
		{"no conference date, passed over a year ago", nil, day(-400), nil, 8, false},
	} {
		site := "https://weekly.example/" + c.name
		res, err := SaveConference(ctx, p, map[string]any{"title": c.name, "website": site,
			"date_start": c.start, "abstract_deadline": c.abstract, "full_paper_deadline": c.fullPaper}, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id=$1", res.ConfID) })
		if _, err := p.Exec(ctx, "UPDATE conferences SET deadline_last_verified = NOW() - make_interval(days => $2) WHERE id = $1",
			res.ConfID, c.checkedDaysAgo); err != nil {
			t.Fatal(err)
		}
		want[site] = c.weekly
	}
	rows, err := LoadWeeklyRows(ctx, p, 1000)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, r := range rows {
		got[r.Website] = true
	}
	for site, weekly := range want {
		if got[site] != weekly {
			t.Errorf("%s: weekly = %v, want %v", site, got[site], weekly)
		}
	}
}
