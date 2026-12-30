package conf

import "testing"

func TestConferenceWebsite(t *testing.T) {
	const notice = "https://www.kuet.ac.bd/notice/12"
	for _, c := range []struct{ name, reported, source, text, want string }{
		{"own site", "https://qpain.org", "https://qpain.org/", "", "https://qpain.org"},
		{"named on the page", "https://iconf.org/2027", notice, "Visit www.ICONF.org/2027", "https://iconf.org/2027"},
		{"made up", "https://conf-example.ac.bd/abc2027", notice, "Conference on Computing", notice},
		{"missing", "", notice, "", notice},
		{"not an address", "to be announced", notice, "", notice},
		{"university homepage", "https://www.kuet.ac.bd/", notice, "", notice},
		{"conference host of a university", "https://iccesd.kuet.ac.bd", notice, "see iccesd.kuet.ac.bd", "https://iccesd.kuet.ac.bd"},
	} {
		if got := ConferenceWebsite(c.reported, c.source, c.text); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}
