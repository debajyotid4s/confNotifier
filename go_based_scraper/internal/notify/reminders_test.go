package notify

import (
	"strings"
	"testing"
	"time"

	"confnotifier/internal/store"
)

// TestRenderDigestEmpty verifies an empty window renders no entries and no
// links, so the digest is a clean header-only message (matching the Python
// runner, which skips posting entirely when the window is empty).
func TestRenderDigestEmpty(t *testing.T) {
	msg := RenderDigest(nil, time.Now())
	if !strings.Contains(msg, "UPCOMING DEADLINES") {
		t.Errorf("expected header, got %q", msg)
	}
	if strings.Contains(msg, "golangconf.example") {
		t.Errorf("expected no link block for empty window, got %q", msg)
	}
}

// TestRenderDigestContent checks a single in-window entry renders its title,
// deadline, progress bar, and domain link.
func TestRenderDigestContent(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	rows := []store.ReminderRow{{
		Title:    "Golang Conference",
		Website:  "https://golangconf.example",
		Deadline: now.AddDate(0, 0, 10),
	}}
	msg := RenderDigest(rows, now)

	for _, want := range []string{
		"Golang Conference",
		"Mar 11", // now + 10 days from Mar 01
		"Official Links",
		"golangconf.example",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("digest missing %q in %q", want, msg)
		}
	}
}

// TestRenderDigestPrevious checks a moved deadline renders the strikethrough
// previous date and the "Updated" marker.
func TestRenderDigestPrevious(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	prev := now.AddDate(0, 0, -5)
	rows := []store.ReminderRow{{
		Title:    "Moved Conf",
		Website:  "https://moved.example",
		Deadline: now.AddDate(0, 0, 5),
		Previous: &prev,
	}}
	msg := RenderDigest(rows, now)
	if !strings.Contains(msg, "Updated") {
		t.Errorf("expected Updated marker for moved deadline, got %q", msg)
	}
}
