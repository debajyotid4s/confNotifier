// Free-text date scanning and plausibility. Port of the matching functions in
// scraper/schema/date_parsing.py.
package conf

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// A date further from now than this is almost always a mis-parse (ahead) or a
// stale edition (behind).
const (
	maxYearsAhead  = 4
	maxYearsBehind = 1
)

// monthDayRe matches a month and day without a year ("August 28").
var monthDayRe = regexp.MustCompile(`(?i)\b([a-z]+)\.?\s+(\d{1,2})\b`)

// IsPlausibleDate reports whether d is close enough to now to be a live
// conference date.
func IsPlausibleDate(d, now time.Time) bool {
	return d.Year() >= now.Year()-maxYearsBehind && d.Year() <= now.Year()+maxYearsAhead
}

// FindDates returns every calendar date in free text, sorted and deduplicated.
//
// It reads ISO, slash and written dates. A month and day without a year is
// resolved only when the text names exactly one year; otherwise it is skipped.
func FindDates(text string) []time.Time {
	// Go's \s is ASCII only, while pages often use non-breaking spaces.
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, text)

	var found []time.Time
	var consumed [][2]int
	scan := func(re *regexp.Regexp, build func(m []string) time.Time) {
		for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
			overlaps := slices.ContainsFunc(consumed, func(c [2]int) bool {
				return loc[0] < c[1] && c[0] < loc[1]
			})
			if overlaps {
				continue
			}
			if d := build(submatches(text, loc)); !d.IsZero() {
				found = append(found, d)
				consumed = append(consumed, [2]int{loc[0], loc[1]})
			}
		}
	}
	scan(isoDateRe, func(m []string) time.Time { return buildDate(m[1], m[2], m[3]) })
	scan(slashDateRe, buildSlashDate)
	scan(textDateRe, buildTextDate)

	if year, ok := singleYear(found); ok {
		scan(monthDayRe, func(m []string) time.Time {
			return buildTextDate([]string{m[0], m[1], m[2], "", "", year})
		})
	}
	slices.SortFunc(found, time.Time.Compare)
	return slices.Compact(found)
}

// submatches slices text by a FindAllStringSubmatchIndex result.
func submatches(text string, loc []int) []string {
	m := make([]string, len(loc)/2)
	for i := range m {
		if loc[2*i] >= 0 {
			m[i] = text[loc[2*i]:loc[2*i+1]]
		}
	}
	return m
}

// singleYear returns the year shared by every date, if there is exactly one.
func singleYear(dates []time.Time) (string, bool) {
	if len(dates) == 0 {
		return "", false
	}
	for _, d := range dates[1:] {
		if d.Year() != dates[0].Year() {
			return "", false
		}
	}
	return dates[0].Format("2006"), true
}
