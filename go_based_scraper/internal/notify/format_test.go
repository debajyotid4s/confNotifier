package notify

import (
	"testing"
	"time"
)

func TestShortTitle(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"3rd International Conference on Computing (ICCIT 2027)", "3rd International Conference on Computing"},
		{"Foo, Bar", "Foo"},
		{"Foo: Bar", "Foo"},
		{"Foo (Bar)", "Foo"},
		{"", ""},
	}
	for _, c := range cases {
		if got := shortTitle(c.in, 0); got != c.want {
			t.Errorf("shortTitle(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestEscapeHTML(t *testing.T) {
	if got := escapeHTML("<b>&\"'</b>"); got != "&lt;b&gt;&amp;&#34;&#39;&lt;/b&gt;" {
		t.Errorf("escapeHTML = %q", got)
	}
	if got := escapeHTML(nil); got != "" {
		t.Errorf("escapeHTML(nil) = %q", got)
	}
}

func TestBuildDeadlineChangeMessage(t *testing.T) {
	old := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	new := time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC)
	msg := BuildDeadlineChangeMessage("ICCIT", "https://e.com", []DeadlineChange{
		{Old: &old, New: &new, Label: "Abstract"},
		{Old: nil, New: &new, Label: "Full Paper"}, // skipped: no old
	})
	if !contains(msg, "Deadline Updated") {
		t.Errorf("missing header:\n%s", msg)
	}
	if !contains(msg, "<s>Jan 10</s> → <b>Feb 10</b>") {
		t.Errorf("missing change line:\n%s", msg)
	}
	if contains(msg, "Full Paper") {
		t.Error("first-time discovery (no old) should be skipped")
	}
}

func TestBuildDeadlineChangeMessageEmpty(t *testing.T) {
	msg := BuildDeadlineChangeMessage("T", "https://e.com", nil)
	if msg != "" {
		t.Errorf("expected empty message, got %q", msg)
	}
}

func TestRenderReminders(t *testing.T) {
	d1 := time.Date(2027, 8, 20, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2027, 8, 10, 0, 0, 0, 0, time.UTC)
	msg := renderReminders([]reminderEntry{
		{deadline: d1, website: "https://a.edu", title: "Conf A"},
		{deadline: d2, website: "https://b.edu", title: "Conf B", previous: &d1},
	}, time.Now())
	// Sorted by deadline: Conf B (Aug 10) before Conf A (Aug 20).
	if indexOf(msg, "Conf B") > indexOf(msg, "Conf A") {
		t.Error("entries not sorted by deadline")
	}
	if !contains(msg, "UPCOMING DEADLINES") {
		t.Error("missing header")
	}
	if !contains(msg, "Updated") {
		t.Error("expected updated marker for changed deadline")
	}
	if !contains(msg, "- a.edu") || !contains(msg, "- b.edu") {
		t.Error("expected domain links")
	}
	if !contains(msg, "Last synced:") {
		t.Error("expected sync timestamp")
	}
}

func TestProgressBars(t *testing.T) {
	wantEmpty := "[" + repeat("░", barLen) + "]"
	if got := progressBar(0); got != wantEmpty {
		t.Errorf("progressBar(0) = %q, want %q", got, wantEmpty)
	}
	wantFull := "[" + repeat("█", barLen) + "]"
	if got := progressBar(100); got != wantFull {
		t.Errorf("progressBar(100) = %q, want %q", got, wantFull)
	}
}

func contains(haystack, needle string) bool {
	return indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func repeat(s string, n int) string {
	var b []byte
	for i := 0; i < n; i++ {
		b = append(b, []byte(s)...)
	}
	return string(b)
}
