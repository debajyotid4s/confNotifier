// Legacy "root_year:{year}:{url}" candidate tags.
package conf

import "strconv"

// ParseRootYearTag splits a legacy “root_year:{year}:{url}“ candidate into
// its real URL and edition year.
//
// The root_year special-source type was retired in favour of path_probe, and no
// new code emits the tag, but pending URLs written by older runs still resolve
// through it. Python keeps this parser for exactly that reason
// (scraper/pipeline/precheck.py::parse_root_year_tag), so Go does too.
//
// The returned year is 0 when the URL carries no tag.
func ParseRootYearTag(raw string) (url string, year int) {
	const prefix = "root_year:"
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
