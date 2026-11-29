// Integration test for the reminder digest against a real Postgres. The poster
// is a fake (no Telegram), so this exercises the real LoadReminderRows query
// while controlling the send outcome.
//go:build integration

package notify

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"confnotifier/internal/store"
)

// fakePoster captures the SendPlain calls SendReminders makes.
type fakePoster struct {
	texts []string
	err   error
}

func (f *fakePoster) SendPlain(_ context.Context, text string) (int, error) {
	f.texts = append(f.texts, text)
	return 200, f.err
}

func testReminderPool(t *testing.T) *store.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	t.Setenv("DATABASE_URL", dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	return p
}

func TestSendRemindersPostsWindow(t *testing.T) {
	ctx := context.Background()
	p := testReminderPool(t)

	// Seed one conference with an in-window abstract deadline; a second,
	// out-of-window conference must be ignored by the query.
	seedConf(t, p, "Window Conf", "https://window.example", 5)
	seedConf(t, p, "Distant Conf", "https://distant.example", 200)

	post := &fakePoster{}
	n, err := SendReminders(ctx, p, post, time.Now())
	if err != nil {
		t.Fatalf("SendReminders: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 in-window entry, got %d", n)
	}
	if len(post.texts) != 1 {
		t.Fatalf("expected 1 post, got %d", len(post.texts))
	}
	if !strings.Contains(post.texts[0], "Window Conf") {
		t.Errorf("digest missing the in-window title: %q", post.texts[0])
	}
	if strings.Contains(post.texts[0], "Distant Conf") {
		t.Errorf("digest must not include the out-of-window title: %q", post.texts[0])
	}

	cleanupConf(t, p, "Window Conf")
	cleanupConf(t, p, "Distant Conf")
}

// TestSendRemindersEmptyWindow verifies a clean no-op (0 posts) when nothing is
// due — matching the Python runner's skip behavior.
func TestSendRemindersEmptyWindow(t *testing.T) {
	ctx := context.Background()
	p := testReminderPool(t)

	post := &fakePoster{}
	n, err := SendReminders(ctx, p, post, time.Now())
	if err != nil {
		t.Fatalf("SendReminders: %v", err)
	}
	if n != 0 || len(post.texts) != 0 {
		t.Errorf("expected empty digest, got n=%d posts=%d", n, len(post.texts))
	}
}

// TestSendRemindersPropagatesPostError verifies a send failure is returned
// (and still reports the entry count) so the CLI can fail the job.
func TestSendRemindersPropagatesPostError(t *testing.T) {
	ctx := context.Background()
	p := testReminderPool(t)
	seedConf(t, p, "Error Conf", "https://error.example", 3)

	post := &fakePoster{err: context.Canceled}
	n, err := SendReminders(ctx, p, post, time.Now())
	if err == nil {
		t.Fatal("expected post error to propagate")
	}
	if n != 1 {
		t.Errorf("expected entry count 1 even on error, got %d", n)
	}
	cleanupConf(t, p, "Error Conf")
}

func seedConf(t *testing.T, p *store.Pool, title, website string, daysAhead int) {
	t.Helper()
	dl := time.Now().UTC().AddDate(0, 0, daysAhead).Format("2006-01-02")
	query := "INSERT INTO conferences (title, website, abstract_deadline) VALUES ($1,$2,$3) " +
		"ON CONFLICT (website, date_start) DO NOTHING"
	if _, err := p.Exec(context.Background(), query, title, website, dl); err != nil {
		t.Fatalf("seed %s: %v", title, err)
	}
}

func cleanupConf(t *testing.T, p *store.Pool, title string) {
	t.Helper()
	if _, err := p.Exec(context.Background(), "DELETE FROM conferences WHERE title = $1", title); err != nil {
		t.Fatalf("cleanup %s: %v", title, err)
	}
}
