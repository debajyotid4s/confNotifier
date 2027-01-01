// Which pages are about a conference that is already saved.
package store

import "testing"

func TestSameShortNameAndYear(t *testing.T) {
	saved := NewConferenceIndex()
	saved.Add(1, "https://icps2026.sust.edu", "International Conference of Physical Sciences (ICPS) 2026", "2026-12-10", nil)
	saved.Add(2, "https://icace.cuet.ac.bd/", "8th International Conference on Advances in Civil Engineering", "2026-12-10", nil)
	saved.Add(3, "https://ictba.example.ac.bd", "ICTBA 2027", "", nil)

	for _, tt := range []struct {
		why, title, website, start string
		want                       int
	}{
		{"another university, two months apart", "International Conference on Pharmaceutical Sciences (ICPS) 2026", "https://www.icps-nsu.com", "2026-10-10", 0},
		{"its own website, other page", "ICPS 2026", "https://icps2026.sust.edu/call-for-papers", "2026-12-10", 1},
		{"its own website, postponed by a month", "ICPS 2026", "http://www.icps2026.sust.edu/", "2026-11-09", 1},
		{"a second website, same days", "ICPS 2026", "https://sust-icps.org", "2026-12-10", 1},
		{"a second website, 14 days apart", "ICPS 2026", "https://sust-icps.org", "2026-12-24", 1},
		{"a second website, 15 days apart", "ICPS 2026", "https://sust-icps.org", "2026-11-25", 0},
		{"the next edition on the same website", "ICPS 2027", "https://icps2026.sust.edu", "2027-12-09", 0},
		{"short name only in the address", "8th Int. Conference on Advances in Civil Engg. (ICACE 2026)", "https://icace.cuet.ac.bd/2026", "2026-12-10", 2},
		{"dates unknown, another website", "ICTBA 2027", "https://ictba.other.edu.bd", "", 0},
		{"dates unknown, same website", "ICTBA 2027", "https://ictba.example.ac.bd/cfp", "2027-08-01", 3},
	} {
		if got := saved.FindByIdentityArgs(tt.title, tt.start, tt.website, nil); got != tt.want {
			t.Errorf("%s: found %d, want %d", tt.why, got, tt.want)
		}
	}
}

// Two saved conferences fit by date: the one on the page's own website is meant.
func TestOwnWebsiteBeatsCloseDates(t *testing.T) {
	saved := NewConferenceIndex()
	saved.Add(1, "https://icps.sust.edu", "ICPS 2027", "2027-10-10", nil)
	saved.Add(2, "https://icps-nsu.com", "ICPS 2027", "2027-10-12", nil)
	if got := saved.FindByIdentityArgs("ICPS 2027", "2027-10-12", "https://icps-nsu.com/cfp", nil); got != 2 {
		t.Errorf("found %d, want 2", got)
	}
}
