// Tests for precheck predicates.
package conf

import (
	"testing"
	"time"
)

func TestHasUsableContent(t *testing.T) {
	if !HasUsableContent(map[string]any{"date_start": "2026-06-01"}) {
		t.Error("expected usable content with date_start")
	}
	if !HasUsableContent(map[string]any{
		"abstract_deadline": "2026-06-01",
	}) {
		t.Error("expected usable content with deadline")
	}
	if HasUsableContent(map[string]any{}) {
		t.Error("expected no usable content for empty map")
	}
}

func TestExtractedDeadlines(t *testing.T) {
	conf := map[string]any{
		"abstract_deadline":       "2026-06-01",
		"abstract_deadline_label": "Abstract Submission",
		"full_paper_deadline":     "2026-07-01",
		"camera_ready_deadline":   "not-a-date",
	}
	dates := ExtractedDeadlines(conf)
	if len(dates) != 2 {
		t.Fatalf("expected 2 parsed deadlines, got %d", len(dates))
	}
	if dates[0].Format("2006-01-02") != "2026-06-01" {
		t.Errorf("first deadline = %s, want 2026-06-01", dates[0].Format("2006-01-02"))
	}
	if dates[1].Format("2006-01-02") != "2026-07-01" {
		t.Errorf("second deadline = %s, want 2026-07-01", dates[1].Format("2006-01-02"))
	}
}

func TestIsConferenceInPast(t *testing.T) {
	now := time.Now()
	if !IsConferenceInPast(map[string]any{
		"date_start": "2020-01-01",
		"date_end":   "2020-01-10",
	}, now) {
		t.Error("expected conference in past")
	}
	if IsConferenceInPast(map[string]any{
		"date_start": "2030-01-01",
		"date_end":   "2030-01-10",
	}, now) {
		t.Error("expected conference NOT in past")
	}
}
