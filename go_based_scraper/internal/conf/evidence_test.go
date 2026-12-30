package conf

import (
	"testing"
	"time"
)

func TestLatestDateStaysWithItsLabel(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct{ typ, date, quote, want string }{
		// The dates of a neighbouring label are not extensions.
		{"full_paper", "2026-12-20", "Paper Submission Deadline 20 December 2026 02 Notification of Acceptance 05 February 2027", "2026-12-20"},
		{"abstract", "2027-01-10", "Abstract submission: 10 January 2027. Full paper submission: 10 February 2027", "2027-01-10"},
		{"full_paper", "2027-02-10", "Abstract submission: 10 January 2027. Full paper submission: 10 February 2027. Camera-ready: 1 March 2027", "2027-02-10"},
		{"abstract", "2026-07-22", "Jul 22, 2026 Extended Abstract Submission Aug 31, 2026 Notification of Acceptance of Abstract", "2026-07-22"},
		{"full_paper", "2027-01-10", "Submission deadline 10 January 2027, registration 1 March 2027", "2027-01-10"},
		// Real extensions still win.
		{"full_paper", "2027-01-10", "Full paper submission 10 January 2027 25 January 2027", "2027-01-25"},
		{"full_paper", "2027-01-10", "Full paper submission: 10 January 2027 (extended to 25 January 2027) Notification: 1 March 2027", "2027-01-25"},
		{"abstract", "2027-01-10", "Submission deadline: 10 January 2027 25 January 2027", "2027-01-25"},
	} {
		got := NormalizeExtraction(map[string]any{"date_start": "2027-04-08",
			c.typ + "_deadline": map[string]any{"date": c.date, "context": c.quote}}, now)[c.typ+"_deadline"]
		if got != c.want {
			t.Errorf("%s %q: got %v, want %s", c.typ, c.quote, got, c.want)
		}
	}
}
