// Date sanitization: normalise every extracted date and drop the ones that
// make no sense. Port of scraper/schema/sanitize.py.
package conf

import (
	"fmt"
	"strings"
	"time"
)

const isoDate = "2006-01-02"

// SanitizeDates rewrites every date field in place as an ISO string or nil.
//
// Rules, in order:
//  1. unparseable, placeholder or implausible-year values become nil
//  2. date_end earlier than date_start is dropped
//  3. when the quoted context shows several dates (a struck-through original
//     beside its extension), the latest plausible one under this deadline's own
//     label is the deadline
//  4. a deadline after the conference ends is dropped as mislabelled
//  5. full_paper before abstract is kept but reported
//
// The notes explain every value that was changed or dropped.
func SanitizeDates(raw map[string]any, now time.Time) (map[string]any, []string) {
	notes := []string{}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	take := func(field string) time.Time {
		value := raw[field]
		if value == nil {
			return time.Time{}
		}
		parsed := CoerceDate(value)
		if parsed.IsZero() {
			text := strings.ToLower(strings.TrimSpace(fmt.Sprint(value)))
			if _, placeholder := nonDates[text]; !placeholder {
				notes = append(notes, fmt.Sprintf("%s: unparseable value '%v' dropped", field, value))
			}
			return time.Time{}
		}
		if !IsPlausibleDate(parsed, now) {
			notes = append(notes, fmt.Sprintf("%s: implausible year %s dropped", field, parsed.Format(isoDate)))
			return time.Time{}
		}
		return parsed
	}

	start, end := take("date_start"), take("date_end")
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		notes = append(notes, fmt.Sprintf("date_end %s precedes date_start %s — dropped",
			end.Format(isoDate), start.Format(isoDate)))
		end = time.Time{}
	}
	raw["date_start"], raw["date_end"] = isoOrNil(start), isoOrNil(end)
	conferenceEnd := end
	if conferenceEnd.IsZero() {
		conferenceEnd = start
	}

	deadlines := make(map[string]time.Time, len(DeadlineTypes))
	for _, typ := range DeadlineTypes {
		field := typ + "_deadline"
		deadline := take(field)
		context, _ := raw[field+"_context"].(string)
		if latest := latestEvidenceDate(deadline, deadlineEvidence(typ, context), now); latest.After(deadline) {
			was := "None"
			if !deadline.IsZero() {
				was = deadline.Format(isoDate)
			}
			notes = append(notes, fmt.Sprintf("%s: multiple dates in evidence, latest wins (%s → %s)",
				field, was, latest.Format(isoDate)))
			deadline = latest
		}
		if !conferenceEnd.IsZero() && deadline.After(conferenceEnd) {
			notes = append(notes, fmt.Sprintf("%s: %s falls after the conference (%s) — dropped",
				field, deadline.Format(isoDate), conferenceEnd.Format(isoDate)))
			deadline = time.Time{}
		}
		raw[field] = isoOrNil(deadline)
		deadlines[typ] = deadline
	}

	abstract, fullPaper := deadlines["abstract"], deadlines["full_paper"]
	if !abstract.IsZero() && !fullPaper.IsZero() && fullPaper.Before(abstract) {
		notes = append(notes, fmt.Sprintf("full_paper_deadline %s precedes abstract_deadline %s — possible swap",
			fullPaper.Format(isoDate), abstract.Format(isoDate)))
	}
	return raw, notes
}

// latestEvidenceDate returns the latest plausible date across the field value
// and its quoted context, or zero when there is no evidence.
func latestEvidenceDate(current time.Time, context string, now time.Time) time.Time {
	latest := current
	for _, d := range FindDates(context) {
		if IsPlausibleDate(d, now) && d.After(latest) {
			latest = d
		}
	}
	return latest
}

// isoOrNil renders a date as YYYY-MM-DD, or nil when it is unset.
func isoOrNil(d time.Time) any {
	if d.IsZero() {
		return nil
	}
	return d.Format(isoDate)
}
