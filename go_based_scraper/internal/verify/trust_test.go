package verify

import (
	"strings"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

func TestUntrusted(t *testing.T) {
	now := time.Date(2026, 12, 29, 14, 15, 0, 0, time.UTC)
	start := "2027-01-26"
	row := store.VerificationRow{DateStart: &start}
	for name, c := range map[string]struct {
		result extract.ExtractResult
		want   string
	}{
		"same edition":    {extract.ExtractResult{"date_start": "2027-01-26"}, ""},
		"postponed":       {extract.ExtractResult{"date_start": "2027-04-10"}, ""},
		"postponed twice": {extract.ExtractResult{"date_start": "2027-08-16"}, ""},
		"no date on page": {extract.ExtractResult{}, ""},
		"next edition":    {extract.ExtractResult{"date_start": "2028-01-20"}, "another edition"},
		"already over":    {extract.ExtractResult{"date_start": "2026-12-01"}, "past conference"},
		"not sure":        {extract.ExtractResult{"confidence": 0.5}, "low confidence"},
		"other page":      {extract.ExtractResult{"is_conference": false}, "not a conference"},
	} {
		r := extract.ExtractResult{"is_conference": true, "confidence": 0.9}
		for k, v := range c.result {
			r[k] = v
		}
		got := untrusted(row, r, now)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: untrusted = %q, want %q", name, got, c.want)
		}
	}
}

// With no conference date on the page, the stored one still drops a deadline
// that falls after the conference.
func TestUntrustedJudgesByStoredDate(t *testing.T) {
	start := "2027-01-26"
	r := extract.ExtractResult{"is_conference": true, "confidence": 0.9,
		"abstract_deadline": "2027-01-10", "full_paper_deadline": "2027-03-01"}
	if got := untrusted(store.VerificationRow{DateStart: &start}, r, time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)); got != "" {
		t.Fatal(got)
	}
	if r["abstract_deadline"] != "2027-01-10" || r["full_paper_deadline"] != nil {
		t.Errorf("deadlines = %v, %v; want 2027-01-10 and none", r["abstract_deadline"], r["full_paper_deadline"])
	}
}
