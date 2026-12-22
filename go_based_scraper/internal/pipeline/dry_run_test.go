package pipeline

import (
	"context"
	"io"
	"log"
	"testing"

	"confnotifier/internal/store"
)

// A dry run fetches and focuses the page but stops before the model: the plan's
// contract is "no DB writes, no Telegram, no Gemini". It must still report what
// it would have sent, so the run validates transport and coverage.
func TestDryRunStopsBeforeModel(t *testing.T) {
	fe := &fakeExtractor{cond: true, conf: true}
	fs := &fakeStore{}
	nf := &fakeNotifier{}
	stats := &RunStats{}
	cp := NewCandidateProcessor(fs, store.NewConferenceIndex(), nil, nil,
		nil, fe, stats, nf, nil)
	cp.SetDryRun(true)

	_, outcome := cp.Process(context.Background(), "https://example.org/conf2027")
	if outcome != WouldExtract {
		t.Fatalf("dry-run outcome = %v, want WOULD_EXTRACT", outcome)
	}
	if fe.calls != 1 {
		t.Fatalf("dry-run must fetch the page once, got %d", fe.calls)
	}
	if fe.modelCalls != 0 {
		t.Fatalf("dry-run must not call the model, got %d call(s)", fe.modelCalls)
	}
	if len(fs.saved) != 0 {
		t.Fatalf("dry-run must not call SaveConference, got %d calls", len(fs.saved))
	}
	if nf.notified != 0 {
		t.Fatalf("dry-run must not notify, got %d calls", nf.notified)
	}
	if got := stats.WouldExtract(); got != 1 {
		t.Fatalf("would-extract count=%d want 1", got)
	}
}

// Dry-run must not bump the retry counter either (that is a DB write).
func TestDryRunRetryNotIncremented(t *testing.T) {
	fe := &fakeExtractor{cond: true, conf: true}
	fs := &fakeStore{}
	cp := NewCandidateProcessor(fs, store.NewConferenceIndex(), nil,
		[]string{"https://example.org/retry"}, nil, fe, &RunStats{}, &fakeNotifier{}, nil)
	cp.SetDryRun(true)

	cp.Process(context.Background(), "https://example.org/retry")
	if fs.incRetry != 0 {
		t.Fatalf("dry-run must not IncrementRetry, got %d", fs.incRetry)
	}
}

// Non-dry run still saves, so the dry-run gating is what changes behaviour.
func TestNormalRunStillSaves(t *testing.T) {
	fe := &fakeExtractor{cond: true, conf: true}
	fs := &fakeStore{}
	cp := NewCandidateProcessor(fs, store.NewConferenceIndex(), nil, nil,
		nil, fe, &RunStats{}, &fakeNotifier{}, nil)
	cp.SetDryRun(false)

	_, outcome := cp.Process(context.Background(), "https://example.org/conf2027")
	if outcome != Saved {
		t.Fatalf("outcome = %v, want SAVED", outcome)
	}
	if len(fs.saved) != 1 {
		t.Fatalf("normal run must save once, got %d", len(fs.saved))
	}
	if fe.modelCalls != 1 {
		t.Fatalf("normal run must call the model once, got %d", fe.modelCalls)
	}
}

// flushSeenLinks in dry-run mode must not touch the DB (nil pool is safe) and
// must not panic.
func TestFlushSeenLinksDryRunNoWrite(t *testing.T) {
	r := &Runner{dryRun: true, pool: nil, logger: log.New(io.Discard, "", 0)}
	r.flushSeenLinks(context.Background(), [][2]string{
		{"https://a.example", "extracted"},
		{"https://b.example", "not_conference"},
	})
}

// flushSeenLinks with an empty row set is a no-op.
func TestFlushSeenLinksEmpty(t *testing.T) {
	r := &Runner{dryRun: false, pool: nil, logger: log.New(io.Discard, "", 0)}
	r.flushSeenLinks(context.Background(), nil)
}
