package conf

import (
	"testing"
	"time"
)

// A future deadline was once rewritten to today and the page then rejected for
// good. Uses the real clock because the bug depended on it.
func TestFutureDeadlineIsKeptAndAccepted(t *testing.T) {
	now := time.Now().UTC()
	for _, days := range []int{0, 1, 13, 15, 45, 200} {
		want := now.AddDate(0, 0, days).Format("2006-01-02")
		out := NormalizeExtraction(map[string]any{
			"full_paper_deadline": map[string]any{"date": want, "context": "Full paper submission"},
		}, now)
		if got := out["full_paper_deadline"]; got != want {
			t.Errorf("+%d days: deadline = %v, want %s", days, got, want)
		}
		if v := ValidateExtraction(out, nil, now); !v.Ok {
			t.Errorf("+%d days: rejected: %s", days, v.Reason)
		}
	}

	yesterday := map[string]any{"full_paper_deadline": now.AddDate(0, 0, -1).Format("2006-01-02")}
	if v := ValidateExtraction(yesterday, nil, now); v.Ok {
		t.Error("a deadline that passed yesterday must be rejected")
	}
}
