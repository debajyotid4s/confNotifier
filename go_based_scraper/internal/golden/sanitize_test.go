package golden

import (
	"slices"
	"testing"

	"confnotifier/internal/conf"
)

type sanitizeCase struct {
	In    map[string]any `json:"in"`
	Out   map[string]any `json:"out"`
	Notes []string       `json:"notes"`
}

// TestSanitizeDates pins every date rule to Python's answers.
func TestSanitizeDates(t *testing.T) {
	var cases []sanitizeCase
	load(t, "sanitize_dates", &cases)
	now := goldenNow(t)
	for i, c := range cases {
		got := conf.NormalizeExtraction(c.In, now)
		for field, want := range c.Out {
			if got[field] != want {
				t.Errorf("case %d %v\n %s: got %v, want %v", i, c.In, field, got[field], want)
			}
		}
		if notes, _ := got["sanitize_notes"].([]string); !slices.Equal(notes, c.Notes) {
			t.Errorf("case %d notes\n got %q\n want %q", i, notes, c.Notes)
		}
	}
}
