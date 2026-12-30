// Pre-check predicates: conference in the past, deadline extraction.
package conf

import (
	"time"
)

// IsConferenceInPast returns true when the conference has finished.
//
// A conference whose start date has passed but whose end date is still ahead is
// running right now, not past — the app wants to keep showing it. Python drops
// anything whose start has passed; see the divergence test in
// internal/golden for why Go differs.
//
// With no usable end date the start date decides on its own.
func IsConferenceInPast(conf map[string]any, now time.Time) bool {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	start := CoerceDate(conf["date_start"])
	if start.IsZero() || !DatePassed(start, now) {
		return false
	}
	end := CoerceDate(conf["date_end"])
	if end.IsZero() {
		// No end date: nothing says it is still running.
		return true
	}
	return DatePassed(end, now)
}

// HasUsableContent returns true when an extraction carries at least one
// fact worth storing: start/end dates or at least one deadline.
func HasUsableContent(conf map[string]any) bool {
	if hasValue(conf["date_start"]) {
		return true
	}
	if hasValue(conf["date_end"]) {
		return true
	}
	for _, typ := range SubmissionTypes {
		if hasValue(conf[typ+"_deadline"]) {
			return true
		}
	}
	return false
}

// hasValue is false for nil too: sanitizing sets every missing date to nil.
func hasValue(v any) bool { return v != nil && v != "" }

// ExtractedDeadlines returns the parsed deadline dates present in an
// extraction, in SubmissionTypes order, skipping unparseable ones.
//
// Python's extracted_deadlines returns date objects, and the dedup index uses
// them to derive an edition year when date_start is unknown. Returning the
// type names instead (as this used to) silently dropped that signal, so
// deadline-only records never merged with their existing edition.
func ExtractedDeadlines(conf map[string]any) []time.Time {
	var out []time.Time
	for _, typ := range SubmissionTypes {
		if d := CoerceDate(conf[typ+"_deadline"]); !d.IsZero() {
			out = append(out, d)
		}
	}
	return out
}
