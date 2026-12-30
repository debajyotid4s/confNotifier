package conf

import (
	"testing"
	"time"
)

func TestOpenDeadlinesOnly(t *testing.T) {
	now := time.Date(2026, 12, 29, 23, 0, 0, 0, time.UTC)
	got, open := OpenDeadlinesOnly(map[string]any{
		"title": "X", "abstract_deadline": "2026-10-30", "full_paper_deadline": "2026-12-29"}, now)
	if _, shown := got["abstract_deadline"]; shown || !open || got["full_paper_deadline"] != "2026-12-29" || got["title"] != "X" {
		t.Errorf("got %v, open=%v; want only today's deadline", got, open)
	}
	if _, open := OpenDeadlinesOnly(map[string]any{"abstract_deadline": "2026-12-28"}, now); open {
		t.Error("yesterday's deadline counted as open")
	}
}

func TestHasUsableContentIgnoresNil(t *testing.T) {
	if HasUsableContent(map[string]any{"date_start": nil, "date_end": nil, "abstract_deadline": nil}) {
		t.Error("a record with every date missing has no usable content")
	}
}
