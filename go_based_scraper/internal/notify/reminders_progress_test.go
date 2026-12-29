package notify

import (
	"strings"
	"testing"
	"time"

	"confnotifier/internal/store"
)

// The expected numbers come from the Python digest: 3 days left reads 90%.
func TestElapsedPct(t *testing.T) {
	for days, want := range map[int]int{0: 100, 1: 97, 3: 90, 7: 77, 10: 67, 15: 50, 29: 3, 30: 0, 45: 0} {
		if got := elapsedPct(days); got != want {
			t.Errorf("elapsedPct(%d) = %d, want %d", days, got, want)
		}
	}
}

// Reproduces a digest the Python bot really posted.
func TestDigestMatchesPythonPost(t *testing.T) {
	previous := time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)
	msg := RenderDigest([]store.ReminderRow{{
		Title:    "7th International Conference on Electrical Engineering and Information & Communication Technology",
		Website:  "https://iceeict.mist.ac.bd/",
		Deadline: time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC),
		Previous: &previous,
	}}, time.Date(2026, 11, 7, 10, 46, 0, 0, time.UTC))
	for _, want := range []string{
		"🔥 <s>Aug 31</s> → <b>Nov 10</b> 📝 <i>Updated</i> — ",
		"[██████████████████░░] 90%",
		"- iceeict.mist.ac.bd\n",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("digest missing %q in:\n%s", want, msg)
		}
	}
}
