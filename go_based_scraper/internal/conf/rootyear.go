// "root_year:{year}:{url}" candidate tags: one edition of a yearless address.
package conf

import "strconv"

const rootYearPrefix = "root_year:"

// RootYearTag names one edition of an address that is reused every year, such
// as https://qpain.org, so each edition is visited once.
func RootYearTag(url string, year int) string {
	return rootYearPrefix + strconv.Itoa(year) + ":" + url
}

// ParseRootYearTag splits a “root_year:{year}:{url}“ candidate into its real
// URL and edition year. Mirrors scraper/pipeline/precheck.py::parse_root_year_tag.
//
// The returned year is 0 when the URL carries no tag.
func ParseRootYearTag(raw string) (url string, year int) {
	const prefix = rootYearPrefix
	if len(raw) <= len(prefix) || raw[:len(prefix)] != prefix {
		return raw, 0
	}
	rest := raw[len(prefix):]
	// Split on the next colon, mirroring Python's url.split(":", 2).
	idx := -1
	for i := 0; i < len(rest); i++ {
		if rest[i] == ':' {
			idx = i
			break
		}
	}
	if idx < 0 {
		return raw, 0
	}
	yearText, realURL := rest[:idx], rest[idx+1:]
	y, err := strconv.Atoi(yearText)
	if err != nil {
		// Python would raise on a non-numeric year; a malformed legacy row is
		// junk, so treat it as an untagged URL rather than failing the run.
		return raw, 0
	}
	return realURL, y
}
