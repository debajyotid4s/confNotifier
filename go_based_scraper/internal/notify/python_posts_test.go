package notify

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"confnotifier/internal/store"
)

var (
	exportLink = regexp.MustCompile(`<a href="([^"]*)">([^<]*)</a>`)
	exportTag  = regexp.MustCompile(`<[^>]*>`)
)

// asExported turns a post into the text Telegram gives when it is copied.
func asExported(post string) string {
	post = exportLink.ReplaceAllString(post, "$2 ($1)")
	return strings.ReplaceAll(exportTag.ReplaceAllString(post, ""), "&amp;", "&")
}

const iceeictTitle = "7th International Conference on Electrical Engineering and Information & Communication Technology"

// These are posts the Python bot really made, copied from the channel. ICEEICT
// passed its deadline on 26 September and left the list; its extension was found
// on the 28th and it came back, still showing the first date it ever had.
func TestDigestIsThePythonDigest(t *testing.T) {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	first := day(time.August, 31)
	iceeict := func(deadline time.Time) store.ReminderRow {
		return store.ReminderRow{Title: iceeictTitle + " (ICEEICT)",
			Website: "https://iceeict.mist.ac.bd/", Deadline: deadline, Previous: &first}
	}
	icfmucc := store.ReminderRow{Title: "3rd International Conference on The Future of the Muslim Ummah Amid Contemporary Challenges",
		Website: "https://icfmucc.netlify.app/", Deadline: day(time.October, 15)}
	const (
		iceeictLine = iceeictTitle + " (https://iceeict.mist.ac.bd/)\n"
		icfmuccLine = "3rd International Conference on The Future of the Muslim Ummah Amid Contemporary Challenges (https://icfmucc.netlify.app/)\n"
		head        = "📚 UPCOMING DEADLINES\nAuto-tracked · updates in real time\n━━━━━━━━━━━━━━━━━━━\n\n"
		links       = "\n\n\n🔗 Official Links\n"
		tail        = "\n\n\n#Bangladesh2026 #CallForPapers\nLast synced: "
	)
	for _, c := range []struct {
		now  time.Time
		rows []store.ReminderRow
		want string
	}{
		{day(time.September, 24).Add(8*time.Hour + 53*time.Minute), []store.ReminderRow{icfmucc, iceeict(day(time.September, 26))},
			head + "🔥 Aug 31 → Sep 26 📝 Updated — " + iceeictLine + "[███████████████████░] 93%\n\n" +
				"✅ Oct 15 — " + icfmuccLine + "[██████░░░░░░░░░░░░░░] 30%" +
				links + "- iceeict.mist.ac.bd\n- icfmucc.netlify.app" + tail + "08:53 UTC"},
		{day(time.September, 27).Add(9*time.Hour + 41*time.Minute), []store.ReminderRow{icfmucc},
			head + "⏳ Oct 15 — " + icfmuccLine + "[████████░░░░░░░░░░░░] 40%" +
				links + "- icfmucc.netlify.app" + tail + "09:41 UTC"},
		{day(time.September, 28).Add(10*time.Hour + 19*time.Minute), []store.ReminderRow{iceeict(day(time.October, 25)), icfmucc},
			head + "⏳ Oct 15 — " + icfmuccLine + "[█████████░░░░░░░░░░░] 43%\n\n" +
				"✅ Aug 31 → Oct 25 📝 Updated — " + iceeictLine + "[██░░░░░░░░░░░░░░░░░░] 10%" +
				links + "- icfmucc.netlify.app\n- iceeict.mist.ac.bd" + tail + "10:19 UTC"},
	} {
		if got := asExported(RenderDigest(c.rows, c.now)); got != c.want {
			t.Errorf("got:\n%s\n\nwant:\n%s", got, c.want)
		}
	}
}

func TestDeadlineUpdatedIsThePythonPost(t *testing.T) {
	from := time.Date(2026, 9, 26, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	got := asExported(BuildDeadlineChangeMessage(iceeictTitle+" (ICEEICT)",
		"https://iceeict.mist.ac.bd/", []DeadlineChange{{Old: &from, New: &to, Label: "Full Paper Submission"}}))
	want := "📢 Deadline Updated\n\n" + iceeictTitle + " (ICEEICT)\n\n" +
		"Full Paper Submission: Sep 26 → Oct 25 📝 Updated\n\n" +
		"🔗 https://iceeict.mist.ac.bd/ (https://iceeict.mist.ac.bd/)"
	if got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
}
