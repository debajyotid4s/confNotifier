package pipeline

import "testing"

func TestFormatReasonCounts(t *testing.T) {
	got := formatReasonCounts(map[string]int{
		"no_signal":       2140,
		"already_decided": 431,
		"junk_segment":    12,
		"weird_reason":    3,
	})
	want := "already_decided=431 no_signal=2140 junk_segment=12 weird_reason=3"
	if got != want {
		t.Fatalf("formatReasonCounts = %q, want %q", got, want)
	}
	if formatReasonCounts(nil) != "none" {
		t.Fatal("empty counts must render as none")
	}
}
