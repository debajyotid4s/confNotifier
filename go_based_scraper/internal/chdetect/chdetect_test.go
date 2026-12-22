// Triage behaviour against a fake model and a fake Telegram sender.
// No live LLM calls: the golden/parity discipline forbids burning quota here.
package chdetect

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeTriager struct {
	verdict  map[string]any
	err      error
	calls    int
	lastAsks string
}

func (f *fakeTriager) Complete(_ context.Context, _, userContent, _ string) (map[string]any, error) {
	f.calls++
	f.lastAsks = userContent
	if f.err != nil {
		return nil, f.err
	}
	return f.verdict, nil
}

type fakeSender struct {
	sent  []string
	err   error
	calls int
}

func (f *fakeSender) SendPlain(_ context.Context, text string) (int, error) {
	f.calls++
	f.sent = append(f.sent, text)
	return 1, f.err
}

func TestClassifyAcceptsKnownVerdict(t *testing.T) {
	tr := &fakeTriager{verdict: map[string]any{
		"verdict":   "redesigned",
		"reason":    "links moved to a PDF list",
		"new_links": []any{"https://x.org/cfp"},
	}}
	v, err := classify(context.Background(), tr, "x.org", "page text", nil)
	if err != nil {
		t.Fatalf("classify: %v", err)
	}
	if v.Verdict != "redesigned" || v.Reason == "" || len(v.NewLinks) != 1 {
		t.Errorf("unexpected verdict %+v", v)
	}
}

func TestClassifyRejectsUnknownVerdict(t *testing.T) {
	tr := &fakeTriager{verdict: map[string]any{"verdict": "exploded"}}
	if _, err := classify(context.Background(), tr, "x.org", "text", nil); err == nil {
		t.Error("expected an error for a verdict outside Verdicts")
	}
}

func TestClassifyRejectsModelFailure(t *testing.T) {
	tr := &fakeTriager{err: errors.New("429")}
	if _, err := classify(context.Background(), tr, "x.org", "text", nil); err == nil {
		t.Error("expected the transport error to surface")
	}
}

func TestClassifyTruncatesPageText(t *testing.T) {
	tr := &fakeTriager{verdict: map[string]any{"verdict": "down"}}
	long := strings.Repeat("a", maxPageTextChars+5000)
	if _, err := classify(context.Background(), tr, "x.org", long, nil); err != nil {
		t.Fatalf("classify: %v", err)
	}
	if !strings.Contains(tr.lastAsks, "Domain: x.org") {
		t.Error("prompt did not name the domain")
	}
	if strings.Contains(tr.lastAsks, long) {
		t.Error("page text was not truncated")
	}
}

func TestIsSafeURL(t *testing.T) {
	good := []string{"https://x.org/cfp", "http://x.org"}
	bad := []string{"", "not a url", "file:///etc/passwd", "javascript:alert(1)", "/relative"}
	for _, u := range good {
		if !isSafeURL(u) {
			t.Errorf("isSafeURL(%q) = false, want true", u)
		}
	}
	for _, u := range bad {
		if isSafeURL(u) {
			t.Errorf("isSafeURL(%q) = true, want false", u)
		}
	}
}

func TestBuildAlertEscapes(t *testing.T) {
	msg := buildAlert("x.org", 12, Verdict{
		Verdict:  "section_removed",
		Reason:   "<script>alert(1)</script>",
		NewLinks: []string{"https://x.org/a", "https://x.org/b"},
	})
	if strings.Contains(msg, "<script>") {
		t.Error("reason was not HTML-escaped")
	}
	if !strings.Contains(msg, "previously ~12") {
		t.Error("baseline missing from the alert")
	}
	if !strings.Contains(msg, "section_removed") {
		t.Error("verdict missing from the alert")
	}
}
