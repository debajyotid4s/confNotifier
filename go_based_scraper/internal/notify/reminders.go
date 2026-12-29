package notify

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"confnotifier/internal/store"
)

const (
	barLen     = 20
	windowDays = 30
	urgentDays = 7
	soonDays   = 20
)

// reminderEntry is one row of the upcoming-deadline digest: the deadline, its
// website, the conference title, and the previous deadline when it changed.
type reminderEntry struct {
	deadline time.Time
	website  string
	title    string
	previous *time.Time
}

func urgencyEmoji(daysLeft int) string {
	switch {
	case daysLeft <= urgentDays:
		return "🔥"
	case daysLeft <= soonDays:
		return "⏳"
	default:
		return "✅"
	}
}

// elapsedPct is how much of the reminder window has passed, 0-100.
func elapsedPct(daysLeft int) int {
	pct := int(math.RoundToEven(100 - float64(daysLeft)/windowDays*100))
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// daysBetween counts calendar days, so the time of day never shifts the result.
func daysBetween(now, deadline time.Time) int {
	today := now.UTC().Truncate(24 * time.Hour)
	return int(deadline.UTC().Truncate(24*time.Hour).Sub(today) / (24 * time.Hour))
}

func progressBar(pct int) string {
	filled := int(math.RoundToEven(float64(pct) / 100 * barLen))
	if filled > barLen {
		filled = barLen
	}
	if filled < 0 {
		filled = 0
	}
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < filled; i++ {
		b.WriteRune('█')
	}
	for i := filled; i < barLen; i++ {
		b.WriteRune('░')
	}
	b.WriteByte(']')
	return b.String()
}

// renderReminders builds the "upcoming deadlines" digest message. Entries are
// sorted by deadline then website; each renders as a headed line with a
// progress bar, followed by a distinct-domain link block.
func renderReminders(entries []reminderEntry, now time.Time) string {
	sorted := make([]reminderEntry, len(entries))
	copy(sorted, entries)
	sortEntries(sorted)

	var blocks, links []string
	seen := map[string]bool{}
	for _, e := range sorted {
		daysLeft := daysBetween(now, e.deadline)
		short := escapeHTML(shortTitle(e.title, 0))
		link := fmt.Sprintf(`<a href="%s">%s</a>`, escapeHTML(e.website), short)

		head := fmt.Sprintf("%s <b>%s</b> — %s",
			urgencyEmoji(daysLeft), e.deadline.Format("Jan 02"), link)
		if e.previous != nil {
			head = fmt.Sprintf("%s <s>%s</s> → <b>%s</b> 📝 <i>Updated</i> — %s",
				urgencyEmoji(daysLeft), e.previous.Format("Jan 02"),
				e.deadline.Format("Jan 02"), link)
		}
		blocks = append(blocks, head+"\n<code>"+progressBar(elapsedPct(daysLeft))+" "+
			fmt.Sprintf("%d%%", elapsedPct(daysLeft))+"</code>")

		domain := stripScheme(e.website)
		if domain != "" && !seen[domain] {
			seen[domain] = true
			links = append(links, "- "+domain)
		}
	}

	synced := time.Now().UTC().Format("15:04")
	return fmt.Sprintf(
		"<b>📚 UPCOMING DEADLINES</b>\n"+
			"<i>Auto-tracked · updates in real time</i>\n"+
			"━━━━━━━━━━━━━━━━━━━\n\n"+
			"%s\n\n"+
			"<blockquote expandable>\n🔗 <b>Official Links</b>\n%s\n</blockquote>\n\n"+
			"#Bangladesh%d #CallForPapers\n<i>Last synced: %s UTC</i>",
		strings.Join(blocks, "\n\n"),
		strings.Join(links, "\n"),
		time.Now().Year(),
		synced,
	)
}

func stripScheme(u string) string {
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	return strings.TrimSuffix(u, "/")
}

func sortEntries(e []reminderEntry) {
	for i := 1; i < len(e); i++ {
		for j := i; j > 0 && !earlierEntry(e[j-1], e[j]); j-- {
			e[j-1], e[j] = e[j], e[j-1]
		}
	}
}

func earlierEntry(a, b reminderEntry) bool {
	if !a.deadline.Equal(b.deadline) {
		return a.deadline.Before(b.deadline)
	}
	return a.website < b.website
}

// plainPoster is the subset of *HTTPTelegram SendReminders depends on, so the
// digest sender can be tested against a fake without hitting Telegram.
type plainPoster interface {
	SendPlain(ctx context.Context, text string) (int, error)
}

// RenderDigest converts loaded reminder rows into the UPCOMING DEADLINES digest
// message. It is pure (no I/O) so the rendering can be tested without a database.
func RenderDigest(rows []store.ReminderRow, now time.Time) string {
	entries := make([]reminderEntry, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, reminderEntry{
			deadline: r.Deadline,
			website:  r.Website,
			title:    r.Title,
			previous: r.Previous,
		})
	}
	return renderReminders(entries, now)
}

// SendReminders loads the upcoming-deadline digest, renders it, and posts it to
// the channel via tg. It returns the number of deadline entries digesting; 0
// means nothing was due (a clean no-op, not an error), matching the Python
// send_reminders shim, which skips the digest when the window is empty.
func SendReminders(ctx context.Context, p *store.Pool, tg plainPoster, now time.Time) (int, error) {
	rows, err := store.LoadReminderRows(ctx, p)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if _, err := tg.SendPlain(ctx, RenderDigest(rows, now)); err != nil {
		return len(rows), err
	}
	return len(rows), nil
}
