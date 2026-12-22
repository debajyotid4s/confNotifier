// Regression tests for the legacy root_year tag parser.
package conf

import "testing"

func TestParseRootYearTag(t *testing.T) {
	cases := []struct {
		in   string
		url  string
		year int
	}{
		{"root_year:2026:https://example.edu/cfp", "https://example.edu/cfp", 2026},
		{"root_year:2027:https://x.org", "https://x.org", 2027},
		{"https://example.edu/cfp", "https://example.edu/cfp", 0},
		{"root_year:", "root_year:", 0},
		// A non-numeric or missing year is junk: Python would raise, Go treats
		// the row as untagged rather than failing the whole run.
		{"root_year:abc:https://x.org", "root_year:abc:https://x.org", 0},
		{"root_year:nocolon", "root_year:nocolon", 0},
	}
	for _, c := range cases {
		gotURL, gotYear := ParseRootYearTag(c.in)
		if gotURL != c.url || gotYear != c.year {
			t.Errorf("ParseRootYearTag(%q) = (%q, %d), want (%q, %d)",
				c.in, gotURL, gotYear, c.url, c.year)
		}
	}
}
