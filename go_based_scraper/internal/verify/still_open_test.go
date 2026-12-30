package verify

import (
	"testing"
	"time"
)

// ICFMUCC-2027's move from Oct 15 to Oct 30 was found on Dec 29, two months
// after the new date, and must not be announced.
func TestStillOpenDropsPassedDeadlines(t *testing.T) {
	now := time.Date(2026, 12, 29, 14, 15, 0, 0, time.UTC)
	got := stillOpen([]deadlineChange{
		{old: "2026-10-15", new: "2026-10-30", label: "passed"},
		{old: "2026-12-20", new: "2026-12-29", label: "today"},
		{old: "2026-12-20", new: "2027-01-10", label: "ahead"},
	}, now)
	if len(got) != 2 || got[0].label != "today" || got[1].label != "ahead" {
		t.Fatalf("stillOpen = %v, want today and ahead", got)
	}
}
