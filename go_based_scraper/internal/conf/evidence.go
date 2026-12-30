// Which part of a deadline's quoted text may move the deadline later.
package conf

import "strings"

// otherDateWords introduce a date that is not a submission deadline. They are
// broader than PostSubmissionKeywords, which decide whether a whole quote is
// mislabelled; these only mark where the deadline's own dates end.
var otherDateWords = []string{
	"notification", "acceptance", "accepted", "camera", "final version", "registration",
	"payment", "early bird", "conference date", "date of conference", "presentation",
}

// deadlineEvidence returns the part of a quote that belongs to one deadline: from
// its own label up to the next one. A quote often runs on ("Paper Submission
// Deadline 20 December 2026 Notification of Acceptance 05 February 2027"), and
// "the latest date wins" would then store the notification date.
//
// It returns "" when the dates cannot be told apart, as when they stand before
// their labels; the date the model gave is then kept.
func deadlineEvidence(typ, quote string) string {
	lower := strings.ToLower(quote)
	others := append([]string(nil), otherDateWords...)
	for other, words := range FieldKeywords {
		if other != typ {
			others = append(others, words...)
		}
	}
	start, end := firstWord(lower, FieldKeywords[typ])
	if start < 0 || len(FindDates(quote[:start])) > 0 {
		if at, _ := firstWord(lower, others); at >= 0 {
			return ""
		}
		return quote
	}
	if at, _ := firstWord(lower[end:], others); at >= 0 {
		return quote[start : end+at]
	}
	return quote[start:]
}

// firstWord returns the span of the earliest of words in text, or -1.
func firstWord(text string, words []string) (start, end int) {
	start = -1
	for _, w := range words {
		if at := strings.Index(text, w); at >= 0 && (start < 0 || at < start) {
			start, end = at, at+len(w)
		}
	}
	return start, end
}
