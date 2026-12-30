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

func startOfDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
