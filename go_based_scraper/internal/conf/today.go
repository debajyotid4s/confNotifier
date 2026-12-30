// The one rule for "has this date passed?", shared by every path that saves or
// posts a date: new conferences, the deadline recheck and the channel posts.
package conf

import "time"

// MinConfidence is the floor below which an extraction is not trusted.
const MinConfidence = 0.75

// DatePassed reports whether d is before today (UTC, like CURRENT_DATE in the
// database). It compares calendar days: a deadline due today is still open, and
// a conference on its last day is still running.
func DatePassed(d, now time.Time) bool {
	return d.Before(startOfDay(now))
}

// HasOpenDeadlineWithin reports whether a submission deadline falls between
// today and days from now.
func HasOpenDeadlineWithin(conf map[string]any, days int, now time.Time) bool {
	last := startOfDay(now).AddDate(0, 0, days)
	for _, d := range ExtractedDeadlines(conf) {
		if !DatePassed(d, now) && !d.After(last) {
			return true
		}
	}
	return false
}

// OpenDeadlinesOnly returns a copy of conf without the deadlines that have
// passed, and whether any is left. It is the last check before a post.
func OpenDeadlinesOnly(conf map[string]any, now time.Time) (map[string]any, bool) {
	out := make(map[string]any, len(conf))
	for k, v := range conf {
		out[k] = v
	}
	open := false
	for _, typ := range SubmissionTypes {
		d := CoerceDate(conf[typ+"_deadline"])
		if d.IsZero() || DatePassed(d, now) {
			delete(out, typ+"_deadline")
			continue
		}
		open = true
	}
	return out, open
}

func startOfDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
