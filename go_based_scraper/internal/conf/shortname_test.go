package conf

import (
	"testing"
	"time"
)

func TestShortName(t *testing.T) {
	for _, tt := range []struct{ title, website, want string }{
		{"International Conference of Physical Sciences (ICPS) 2026", "https://icps2026.sust.edu", "icps"},
		{"9th International Conference on Mechanical, Industrial and Energy Engineering", "https://icmiee.kuet.ac.bd/", "icmiee"},
		{"9th International Conference on Engineering Research, Innovation and Education", "https://icerie2027.sust.edu", "icerie"},
		{"8th International Conference on Chemical Engineering", "https://icche-buet.com/", "icche"},
		{"International Conference on Recent Progresses in Science, Engineering and Technology", "https://csa.ru.ac.bd/icrpset/2026/", "icrpset"},
		{"International Conference on Pharmaceutical Sciences", "https://www.northsouth.edu/icps.html", "icps"},
		{"International Conference on Emerging Frontiers in Advanced Sciences and Technologies 2026", "https://efast.pust.ac.bd/", "efast"},
		// Nothing usable in the address: a general word, a department, a news page.
		{"International Conference on Civil Engineering 2026", "https://conf.ce.buet.ac.bd", "engineering"},
		{"Symposium on Quantum Optics", "https://phy.du.ac.bd/", "quantumoptics"},
		{"Innovation for Society 2027", "https://www.uttara.ac.bd/pre-registration-for-innovation-for-society-2027-is-now-open/", "innovationsociety"},
		{"Symposium on Quantum Optics", "not a url", "quantumoptics"},
	} {
		if got := ShortName(tt.title, tt.website); got != tt.want {
			t.Errorf("ShortName(%q, %s) = %q, want %q", tt.title, tt.website, got, tt.want)
		}
	}
}

func TestConferenceCode(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		title, website string
		start          time.Time
		want           string
	}{
		{"ICPS", "https://icps.sust.edu", start, "icps:2026:321123"},
		{"ICPS 2028", "https://icps.sust.edu", time.Time{}, "icps:2028:321123"},
		{"ICPS", "https://icps.sust.edu", time.Time{}, "icps:tba:321123"},
		{"আন্তর্জাতিক সম্মেলন", "https://du.ac.bd/123", start, "conf:2026:321123"},
	} {
		if got := ConferenceCode(tt.title, tt.website, tt.start, nil, 321123); got != tt.want {
			t.Errorf("code of %s = %q, want %q", tt.title, got, tt.want)
		}
	}
}
