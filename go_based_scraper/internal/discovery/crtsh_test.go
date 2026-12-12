package discovery

import (
	"testing"
	"time"
)

func TestNormalizeCertName(t *testing.T) {
	cases := map[string]string{
		"www.buet.ac.bd":    "www.buet.ac.bd",
		"MAIL.BUET.AC.BD":   "mail.buet.ac.bd",
		"":                  "",
		"foo\\bar.ac.bd":    "",
		"  eee.buet.ac.bd ": "eee.buet.ac.bd",
	}
	for in, want := range cases {
		if got := normalizeCertName(in); got != want {
			t.Errorf("normalizeCertName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsConferenceDomain(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	ok := []string{
		"iccit2027.buet.ac.bd",
		"icerie.sust.edu.bd",
		"conf.edu.bd",
		"conference.hstu.ac.bd",
	}
	for _, d := range ok {
		if !isConferenceDomain(d, now) {
			t.Errorf("isConferenceDomain(%q) = false, want true", d)
		}
	}
	bad := []string{
		// Generic hosts: a certificate is not a CFP signal.
		"buet.ac.bd", "cse.buet.ac.bd", "iu.ac.bd",
		// Infrastructure.
		"mail.buet.ac.bd", "vpn.buet.ac.bd", "webmail.ru.ac.bd",
		"portal2027.cu.ac.bd", "library.ku.ac.bd",
		// Schools and random hosts.
		"abduljabbarhs.edu.bd", "randomhost.du.ac.bd",
		// Past edition and non-BD TLD.
		"icap2019.sust.edu.bd", "example.com", "abc.edu",
	}
	for _, d := range bad {
		if isConferenceDomain(d, now) {
			t.Errorf("isConferenceDomain(%q) = true, want false", d)
		}
	}
}

func TestDefaultQueries(t *testing.T) {
	c := NewClient(nil)
	if len(c.queries) == 0 {
		t.Fatal("expected default queries")
	}
}
