package verify

import (
	"context"
	"errors"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// fakeExtractor serves canned page text per URL and one canned extraction.
type fakeExtractor struct {
	only  string // when set, every other address fails to load
	texts map[string]string
	fails map[string]bool
	byURL map[string]extract.ExtractResult
	calls []string
}

func (f *fakeExtractor) Extract(_ context.Context, url string) (string, error) {
	f.calls = append(f.calls, url)
	if f.fails[url] || (f.only != "" && url != f.only) {
		return "", errors.New("fetch failed")
	}
	return f.texts[url], nil
}

func (f *fakeExtractor) ExtractConferences(_ context.Context, _, sourceURL string, _ map[string]any, _ time.Time, _ *extract.Client) (extract.ExtractResult, error) {
	if r, ok := f.byURL[sourceURL]; ok {
		return r, nil
	}
	return extract.ExtractResult{"is_conference": true, "confidence": 0.9}, nil
}

// TestReExtractFallsBackToWebsite: when raw_source cannot be fetched, the
// reported website is tried instead of giving up on the conference.
func TestReExtractFallsBackToWebsite(t *testing.T) {
	f := &fakeExtractor{
		texts: map[string]string{"https://site.test/conf": "Call for papers text"},
		fails: map[string]bool{"https://site.test/cfp": true},
	}
	v := &Verifier{extract: f, nowf: time.Now}
	row := store.VerificationRow{Title: "T", Website: "https://site.test/conf", RawSource: "https://site.test/cfp"}

	result, used, err := v.reExtract(context.Background(), row, map[string]any{})
	if err != nil || result == nil {
		t.Fatalf("reExtract: result=%v err=%v", result, err)
	}
	if used != "https://site.test/conf" {
		t.Errorf("used URL=%q want the website", used)
	}
}

// TestReExtractSkipsInconclusiveFirstPage: a page that is not a conference must
// not end the attempt; the second URL may still be the real CFP.
func TestReExtractSkipsInconclusiveFirstPage(t *testing.T) {
	f := &fakeExtractor{
		texts: map[string]string{
			"https://site.test/":    "department news",
			"https://site.test/cfp": "conference page",
		},
		byURL: map[string]extract.ExtractResult{
			"https://site.test/":    {"is_conference": false},
			"https://site.test/cfp": {"is_conference": true, "confidence": 0.9},
		},
	}
	v := &Verifier{extract: f, nowf: time.Now}
	row := store.VerificationRow{Title: "T", Website: "https://site.test/cfp", RawSource: "https://site.test/"}

	result, used, err := v.reExtract(context.Background(), row, map[string]any{})
	if err != nil || result == nil {
		t.Fatalf("reExtract: result=%v err=%v", result, err)
	}
	if used != "https://site.test/cfp" {
		t.Errorf("used URL=%q want the CFP page", used)
	}
	if len(f.calls) != 2 {
		t.Errorf("calls=%v want both URLs tried", f.calls)
	}
}

// TestCandidateURLsDropsUnusable covers duplicates, missing values and schemes
// that would otherwise be handed to an HTTP client.
func TestCandidateURLsDropsUnusable(t *testing.T) {
	got := candidateURLs("", "ftp://x.test/a", "https://x.test/a", "https://x.test/a", "https://x.test/b")
	if len(got) != 2 || got[0] != "https://x.test/a" || got[1] != "https://x.test/b" {
		t.Fatalf("candidateURLs=%v want [https://x.test/a https://x.test/b]", got)
	}
}

// TestDeadlinesLostWarnsOnlyWhenNothingWasFound: the warning fires when the DB
// had deadlines and the re-extraction found none.
func TestDeadlinesLostWarnsOnlyWhenNothingWasFound(t *testing.T) {
	stored := map[string]any{"abstract": "2027-01-01", "full_paper": "2027-02-01"}
	lost, had := deadlinesLost(stored, extract.ExtractResult{})
	if !lost || had != 2 {
		t.Fatalf("lost=%v had=%d want true/2", lost, had)
	}
	lost, _ = deadlinesLost(stored, extract.ExtractResult{"full_paper_deadline": "2027-02-01"})
	if lost {
		t.Error("lost=true although an extraction deadline is present")
	}
	if lost, _ := deadlinesLost(map[string]any{}, extract.ExtractResult{}); lost {
		t.Error("lost=true when the DB had no deadlines")
	}
}
