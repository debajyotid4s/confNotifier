package conf

import (
	"testing"
	"time"
)

func hostTestNow() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) }

func TestIsConferenceHostnameAccepts(t *testing.T) {
	for _, host := range []string{
		"iccit2027.buet.ac.bd",
		"icerie.sust.edu.bd",
		"*.icmiee2027.kuet.ac.bd",
		"becithcon.bracu.ac.bd",
		"conference2027.nstu.edu.bd",
		"conf.edu.bd",
	} {
		if !IsConferenceHostname(host, hostTestNow()) {
			t.Errorf("IsConferenceHostname(%q) = false, want true", host)
		}
	}
}

func TestIsConferenceHostnameRejects(t *testing.T) {
	for _, host := range []string{
		"autodiscover.du.ac.bd",
		"webmail.ru.ac.bd",
		"portal.cu.ac.bd",
		"portal2027.cu.ac.bd", // year suffix must not bypass the infra list
		"library.ku.ac.bd",
		"moodle.sust.edu.bd",
		"icap2019.sust.edu.bd", // past edition
		"randomhost.du.ac.bd",
		"abduljabbarhs.edu.bd",
		"buet.ac.bd", // bare university homepage: no signal
		"",
	} {
		if IsConferenceHostname(host, hostTestNow()) {
			t.Errorf("IsConferenceHostname(%q) = true, want false", host)
		}
	}
}

func TestFilterReason(t *testing.T) {
	now := hostTestNow()
	cases := []struct {
		url  string
		want string
	}{
		{"https://webmail.ru.ac.bd", "junk_segment"},
		{"https://randomhost.du.ac.bd", "no_signal"},
		{"https://randomhost.du.ac.bd/", "no_signal"},
		// A path may carry the signal, so a no-signal host is left to the LLM.
		{"https://du.ac.bd/iccit-2027-call-for-papers", ""},
		{"https://iccit2027.buet.ac.bd", ""},
		{"https://iccit2027.buet.ac.bd/cfp", ""},
		{"https://old.ku.ac.bd/icap2019", "stale_year"},
		{"https://ku.ac.bd/file.pdf", "non_html"},
		{"https://a.bd\nmail.a.bd", "malformed"},
	}
	for _, c := range cases {
		if got := FilterReason(c.url, now); got != c.want {
			t.Errorf("FilterReason(%q) = %q, want %q", c.url, got, c.want)
		}
	}
}

func TestIsStaleReason(t *testing.T) {
	if !IsStaleReason("stale_year") || !IsStaleReason("stale_wording") {
		t.Error("stale reasons must be recognised")
	}
	if IsStaleReason("blocked_host") {
		t.Error("blocked_host is not a stale reason")
	}
}
