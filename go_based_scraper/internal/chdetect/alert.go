// Alerting for a confirmed homepage structure change.
package chdetect

import (
	"context"
	"html"
	"log"
	"strconv"
	"strings"
	"time"

	"confnotifier/internal/store"
)

// alertIfDue sends one Telegram alert for a domain, at most once per
// AlertIntervalHours. Mirrors scraper/change_detector/alert.py::_alert_if_due.
func alertIfDue(ctx context.Context, p *store.Pool, domain string, baseline int,
	v Verdict, sender Sender, now time.Time, logger *log.Logger) {

	last, err := LastAlerted(ctx, p, domain)
	if err == nil && !last.IsZero() && now.Sub(last).Hours() < AlertIntervalHours {
		return
	}
	msg := buildAlert(domain, baseline, v)
	if sender == nil {
		return
	}
	if _, err := sender.SendPlain(ctx, msg); err != nil {
		logger.Printf("change_detector: alert send failed for %s: %v", domain, err)
		return
	}
	if err := MarkAlerted(ctx, p, domain); err != nil {
		logger.Printf("change_detector: mark alerted %s: %v", domain, err)
	}
	logger.Printf("change_detector: alerted for %s", domain)
}

// buildAlert renders the Telegram message. HTML-escaped like the Python
// original, which runs every interpolated value through escape_html.
func buildAlert(domain string, baseline int, v Verdict) string {
	lines := []string{
		"⚠️ <b>Homepage change detected</b>",
		"",
		"<b>" + html.EscapeString(domain) + "</b> — previously ~" +
			strconv.Itoa(baseline) + " conference link(s) on the homepage, now 0.",
		"Verdict: <b>" + html.EscapeString(v.Verdict) + "</b>",
	}
	if v.Reason != "" {
		lines = append(lines, "Reason: "+html.EscapeString(v.Reason))
	}
	if len(v.NewLinks) > 0 {
		lines = append(lines, "", "New conference links found:")
		for i, u := range v.NewLinks {
			if i >= 5 {
				break
			}
			lines = append(lines, "  • "+html.EscapeString(u))
		}
	}
	return strings.Join(lines, "\n")
}
