//go:build integration

package verify

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

type fakePoster struct{ posts []string }

func (f *fakePoster) SendPlain(_ context.Context, text string) (int, error) {
	f.posts = append(f.posts, text)
	return 1, nil
}

// TestRecheckAnnouncesOnlyOpenDeadlines replays ICFMUCC-2027: its abstract
// deadline had moved, but to a date two months gone. The new date is saved and
// nothing is posted; an extension that is still open is posted once.
func TestRecheckAnnouncesOnlyOpenDeadlines(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	const site = "https://recheck.example/"
	res, err := store.SaveConference(ctx, p, map[string]any{
		"title": "Recheck <Test> Conf", "website": site, "raw_source": site, "date_start": day(28),
		"abstract_deadline": day(-75), "full_paper_deadline": day(-19),
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id = $1", res.ConfID) })

	recheck := func(abstract, fullPaper string) []string {
		t.Helper()
		rows, err := store.LoadVerificationRows(ctx, p, VerifyWindowDays)
		if err != nil {
			t.Fatal(err)
		}
		poster := &fakePoster{}
		v := New(p, &fakeExtractor{byURL: map[string]extract.ExtractResult{site: {
			"is_conference": true, "confidence": 0.9, "date_start": day(28),
			"abstract_deadline": abstract, "abstract_deadline_label": "Abstract Submission",
			"full_paper_deadline": fullPaper, "full_paper_deadline_label": "Full Paper Submission",
		}}}, poster, nil)
		found := false
		for _, row := range rows {
			if row.ID == res.ConfID {
				found = true
				if _, err := v.processRow(ctx, row); err != nil {
					t.Fatal(err)
				}
			}
		}
		if !found {
			t.Fatal("conference not picked for the recheck")
		}
		return poster.posts
	}

	if posts := recheck(day(-60), day(-19)); len(posts) != 0 {
		t.Errorf("a deadline already passed was posted: %q", posts)
	}
	var saved string
	if err := p.QueryRow(ctx, "SELECT abstract_deadline::text FROM conferences WHERE id = $1", res.ConfID).Scan(&saved); err != nil || saved != day(-60) {
		t.Errorf("saved abstract deadline = %q (%v), want %s", saved, err, day(-60))
	}
	posts := recheck(day(-60), day(5))
	if len(posts) != 1 || !strings.Contains(posts[0], "Full Paper Submission: ") || !strings.Contains(posts[0], "Recheck &lt;Test&gt; Conf") {
		t.Errorf("open extension: posts = %q", posts)
	}
	if posts := recheck(day(-60), day(5)); len(posts) != 0 {
		t.Errorf("posted again: %q", posts)
	}
}

// A recheck that could read no page is not stamped as done, so the next run
// tries again; one that read a page is.
func TestRunStampsOnlyARealRecheck(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	const site = "https://stamp.example/"
	due := time.Now().UTC().AddDate(0, 0, 9).Format("2006-01-02")
	res, err := store.SaveConference(ctx, p, map[string]any{"title": "Stamp Conf", "website": site, "abstract_deadline": due}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id = $1", res.ConfID) })
	if _, err := p.Exec(ctx, "DELETE FROM daily_tasks WHERE task_name = 'deadline_verification'"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		confidence float64
		stamped    bool
	}{{0.1, false}, {0.9, true}} {
		v := New(p, &fakeExtractor{only: site, byURL: map[string]extract.ExtractResult{
			site: {"is_conference": true, "confidence": c.confidence, "abstract_deadline": due}}}, &fakePoster{}, nil)
		if _, err := v.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if last, err := store.GetTaskLastRun(ctx, p, "deadline_verification"); err != nil || (last != nil) != c.stamped {
			t.Errorf("confidence %.1f: last run = %v (%v), want stamped = %v", c.confidence, last, err, c.stamped)
		}
	}
}

// A conference saved without a deadline is opened once a week until it announces
// one; then it is waiting to be announced like any new conference.
func TestUndatedConferenceReopenedWeekly(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	const site = "https://undated.example/"
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	res, err := store.SaveConference(ctx, p, map[string]any{"title": "Undated Conf", "website": site, "raw_source": site}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id = $1", res.ConfID) })
	age := func(days int) {
		t.Helper()
		if _, err := p.Exec(ctx, "UPDATE conferences SET created_at = NOW() - make_interval(days => $2), "+
			"deadline_last_verified = CASE WHEN deadline_last_verified IS NULL THEN NULL ELSE NOW() - make_interval(days => $2) END "+
			"WHERE id = $1", res.ConfID, days); err != nil {
			t.Fatal(err)
		}
	}
	page := extract.ExtractResult{"is_conference": true, "confidence": 0.9}
	ext := &fakeExtractor{byURL: map[string]extract.ExtractResult{site: page}, fails: map[string]bool{}}
	poster := &fakePoster{}
	opened := func() int {
		t.Helper()
		ext.calls = nil
		if _, err := New(p, ext, poster, nil).Run(ctx); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, u := range ext.calls {
			if u == site {
				n++
			}
		}
		return n
	}
	step := func(name string, want int) {
		t.Helper()
		if got := opened(); got != want {
			t.Errorf("%s: opened %d time(s), want %d", name, got, want)
		}
	}
	step("just saved", 0)
	age(8)
	ext.fails[site] = true
	step("a week later, site down", 1)
	ext.fails[site] = false
	step("next recheck, site back", 1)
	step("right after", 0)
	age(6)
	step("six days later", 0)
	age(8)
	page["date_start"], page["abstract_deadline"], page["abstract_deadline_label"] = day(90), day(12), "Abstract Submission"
	step("deadline announced", 1)
	if len(poster.posts) != 0 {
		t.Errorf("a first deadline was posted as a change: %q", poster.posts)
	}
	pending, err := store.LoadUnnotifiedConferences(ctx, p, VerifyWindowDays)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range pending {
		if c.ID == res.ConfID {
			found = c.DateStart != nil && *c.DateStart == day(90) && len(c.Deadlines) == 1 && c.Deadlines[0].Date == day(12)
		}
	}
	if !found {
		t.Error("the conference is not waiting to be announced with its new dates")
	}
}

// AICBM 2026 (27 November 2026) became ICEDBR 2027 (17-18 June 2027). Only its
// deadline was updated, leaving one after the conference: such a row is opened
// again and gets its new date and name, without a post.
func TestPostponedConferenceIsCorrected(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	const site = "https://postponed.example/"
	res, err := store.SaveConference(ctx, p, map[string]any{"title": "AICBM 2026", "website": site, "raw_source": site,
		"date_start": day(-33), "date_end": day(-32), "full_paper_deadline": day(111)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE id = $1", res.ConfID) })
	if _, err := p.Exec(ctx, "UPDATE conferences SET created_at = NOW() - INTERVAL '60 days' WHERE id = $1", res.ConfID); err != nil {
		t.Fatal(err)
	}
	ext := &fakeExtractor{only: site, byURL: map[string]extract.ExtractResult{site: {
		"is_conference": true, "confidence": 0.9, "title": "ICEDBR 2027",
		"date_start": day(169), "date_end": day(170), "full_paper_deadline": day(111)}}}
	poster := &fakePoster{}
	for i := 0; i < 2; i++ {
		if _, err := New(p, ext, poster, nil).Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var title, start, end, deadline string
	if err := p.QueryRow(ctx, "SELECT title, date_start::text, date_end::text, full_paper_deadline::text FROM conferences WHERE id = $1",
		res.ConfID).Scan(&title, &start, &end, &deadline); err != nil {
		t.Fatal(err)
	}
	if title != "ICEDBR 2027" || start != day(169) || end != day(170) || deadline != day(111) {
		t.Errorf("stored %q %s to %s, deadline %s", title, start, end, deadline)
	}
	opened := 0
	for _, u := range ext.calls {
		if u == site {
			opened++
		}
	}
	if opened != 1 || len(poster.posts) != 0 {
		t.Errorf("opened %d time(s), posts %q; want once and none", opened, poster.posts)
	}
}
