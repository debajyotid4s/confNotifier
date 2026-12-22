// Internal date parsing helpers: coercion and regex.
package conf

import (
	"regexp"
	"strings"
	"time"
)

var nonDates = map[string]struct{}{
	"": {}, "tba": {}, "tbd": {}, "n/a": {}, "na": {}, "none": {},
	"null": {}, "unknown": {}, "to be announced": {}, "to be decided": {},
	"not announced": {}, "coming soon": {},
}

var months = map[string]int{
	"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3,
	"apr": 4, "april": 4, "may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7,
	"aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9,
	"oct": 10, "october": 10, "nov": 11, "november": 11,
	"dec": 12, "december": 12,
}

// coerceDateRe and coerceSlashRe mirror Python's coerce_date, which anchors
// both patterns with re.match: the ISO form must start the string (so
// "2027-01-20T12:00:00Z" parses) and the slash form must span it whole.
// The earlier word-boundary search missed any timestamp-shaped value.
var coerceDateRe = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})`)
var coerceSlashRe = regexp.MustCompile(`^(\d{1,2})[/.](\d{1,2})[/.](\d{4})$`)

// isoDateRe and slashDateRe are the free-text scanners used by FindDates,
// where the date can appear anywhere in a paragraph.
var isoDateRe = regexp.MustCompile(`\b(\d{4})-(\d{1,2})-(\d{1,2})\b`)
var slashDateRe = regexp.MustCompile(`\b(\d{1,2})[/.](\d{1,2})[/.](\d{4})\b`)

// textDateRe and monthDayRe carry (?i) because the Python originals are
// re.IGNORECASE; without it a capitalised month name never matches.
var textDateRe = regexp.MustCompile(
	`(?i)(?:(?P<m1>[a-z]+)\.?\s+(?P<d1>\d{1,2})|(?P<d2>\d{1,2})\s+(?P<m2>[a-z]+)\.?)` +
		`[,\s]+(?P<y>(?:19|20)\d{2})`,
)

func coerceString(text string) time.Time {
	text = strings.TrimSpace(text)
	lower := strings.ToLower(text)
	for nd := range nonDates {
		if lower == nd {
			return time.Time{}
		}
	}
	if m := coerceDateRe.FindStringSubmatch(text); m != nil {
		return buildDate(m[1], m[2], m[3])
	}
	if m := coerceSlashRe.FindStringSubmatch(text); m != nil {
		if d := buildSlashDate(m); !d.IsZero() {
			return d
		}
	}
	if m := textDateRe.FindStringSubmatch(text); m != nil {
		return buildTextDate(m)
	}
	return time.Time{}
}
