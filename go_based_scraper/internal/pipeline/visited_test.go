package pipeline

import (
	"context"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

func visitedProcessor(fe *fakeExtractor, st Store, terminal ...string) (*CandidateProcessor, *store.ConferenceIndex) {
	idx := store.NewConferenceIndex()
	return NewCandidateProcessor(st, idx, terminal, nil, nil, fe, &RunStats{}, &fakeNotifier{}, nil), idx
}

func TestVisitedLinkNeverOpenedAgain(t *testing.T) {
	fe := &fakeExtractor{cond: true, conf: true}
	cp, _ := visitedProcessor(fe, &fakeStore{}, "https://example.org/cfp", "root_year:2027:https://qpain.org")
	for _, u := range []string{
		"https://example.org/cfp", "http://www.example.org/cfp/", "https://example.org/cfp?utm_source=x",
		"root_year:2027:https://qpain.org",
	} {
		if _, outcome := cp.Process(context.Background(), u); outcome != AlreadyDecided {
			t.Errorf("%s: outcome = %v, want ALREADY_DECIDED", u, outcome)
		}
	}
	if fe.calls != 0 {
		t.Errorf("opened %d visited page(s)", fe.calls)
	}
	if n := cp.FilteredCounts()["already_visited"]; n != 4 {
		t.Errorf("already_visited = %d, want 4", n)
	}
}

// The new edition has the old edition's website, already visited and saved.
func TestNewEditionAtSavedWebsiteIsSaved(t *testing.T) {
	const site = "https://example.org/conf2027" // what fakeExtractor reports
	fe, fs := &fakeExtractor{cond: true, conf: true}, &fakeStore{}
	cp, idx := visitedProcessor(fe, fs, site)
	idx.Add(7, site, "Test Conf 2026", "2026-04-01", nil)
	if _, outcome := cp.Process(context.Background(), "root_year:2027:"+site); outcome != Saved || len(fs.saved) != 1 {
		t.Errorf("outcome = %v, saved %d, want SAVED once", outcome, len(fs.saved))
	}
}

// lateExtractor reports a future conference whose deadlines have all passed.
type lateExtractor struct{ fakeExtractor }

func (l *lateExtractor) ExtractConferences(ctx context.Context, text, src string, prev map[string]any, now time.Time, c *extract.Client) (extract.ExtractResult, error) {
	out, err := l.fakeExtractor.ExtractConferences(ctx, text, src, prev, now, c)
	out["abstract_deadline"], out["full_paper_deadline"] = nil, "2026-12-20"
	return out, err
}

// QPAIN 2027 was found nine days after its deadline and MediCon 2027 six: keep
// both for the recheck, announce nothing.
func TestConferenceFoundAfterDeadline(t *testing.T) {
	for _, link := range []string{"root_year:2027:https://qpain.org", "https://medicon.sau.ac.bd/"} {
		fs, nf := &fakeStore{}, &fakeNotifier{}
		cp := NewCandidateProcessor(fs, store.NewConferenceIndex(), nil, nil, nil,
			&lateExtractor{fakeExtractor{cond: true, conf: true}}, &RunStats{}, nf, nil)
		cp.nowf = func() time.Time { return time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) }
		if _, outcome := cp.Process(context.Background(), link); outcome != Saved {
			t.Errorf("%s: outcome = %v, want SAVED", link, outcome)
		}
		if nf.notified != 0 {
			t.Errorf("%s: announced a passed deadline", link)
		}
	}
}

func TestVisitedLinkIsNotClaimed(t *testing.T) {
	cp, _ := visitedProcessor(&fakeExtractor{}, &fakeStore{}, "https://example.org/cfp")
	l := NewLoop(cp, &RunStats{}, 50, func([][2]string) {}, nil)
	l.SetProcessingLease("run:1", func(_ context.Context, url, _ string) bool {
		t.Errorf("claimed %s", url)
		return false
	})
	l.Run(context.Background(), []string{"https://example.org/cfp"})
}

func TestQuotaStopStillSavesVisits(t *testing.T) {
	stats := &RunStats{}
	fe := &fakeExtractor{cond: false}
	cp := NewCandidateProcessor(&fakeStore{}, store.NewConferenceIndex(), nil, nil, nil, fe, stats, &fakeNotifier{}, nil)
	var flushed [][2]string
	l := NewLoop(cp, stats, 50, func(rows [][2]string) { flushed = append(flushed, rows...) }, nil)
	l.SetProcessingLease("run:1", func(_ context.Context, url, _ string) bool {
		if url == "https://example.org/conference-b" {
			stats.MarkQuotaExhausted()
		}
		return true
	})
	l.Run(context.Background(), []string{"https://example.org/conference-a", "https://example.org/conference-b", "https://example.org/conference-c"})
	if len(flushed) != 2 {
		t.Errorf("saved %d visit(s) after the quota stop, want 2", len(flushed))
	}
}
