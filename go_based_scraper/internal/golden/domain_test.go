package golden

import (
	"testing"

	"confnotifier/internal/conf"
)

type urlCase struct {
	In  string `json:"in"`
	Out string `json:"out"`
}

type classifyCase struct {
	In       string `json:"in"`
	Accepted bool   `json:"accepted"`
	Reason   string `json:"reason"`
}

type titleCase struct {
	In      string  `json:"in"`
	Out     string  `json:"out"`
	Acronym *string `json:"acronym"`
}

type yearsCase struct {
	In  string `json:"in"`
	Out []int  `json:"out"`
}

type hostCase struct {
	In  string `json:"in"`
	Out bool   `json:"out"`
}

type predCase struct {
	In      string `json:"in"`
	HTML    bool   `json:"html"`
	Blocked bool   `json:"blocked"`
}

func TestCanonicalURL(t *testing.T) {
	var cases []urlCase
	load(t, "canonical_url", &cases)
	for _, c := range cases {
		if got := conf.CanonicalURL(c.In); got != c.Out {
			t.Errorf("CanonicalURL(%q)\n got %q\n want %q", c.In, got, c.Out)
		}
	}
}

func TestClassifyLink(t *testing.T) {
	var cases []classifyCase
	load(t, "classify_link", &cases)
	now := goldenNow(t)
	for _, c := range cases {
		accepted, reason := conf.ClassifyLink(c.In, now)
		if accepted != c.Accepted || reason != c.Reason {
			t.Errorf("ClassifyLink(%q)\n got (%v, %q)\n want (%v, %q)",
				c.In, accepted, reason, c.Accepted, c.Reason)
		}
	}
}

func TestTitleKey(t *testing.T) {
	var cases []titleCase
	load(t, "title_key", &cases)
	for _, c := range cases {
		if got := conf.TitleKey(c.In); got != c.Out {
			t.Errorf("TitleKey(%q)\n got %q\n want %q", c.In, got, c.Out)
		}
	}
}

func TestYearsIn(t *testing.T) {
	var cases []yearsCase
	load(t, "years_in", &cases)
	for _, c := range cases {
		got := conf.YearsIn(c.In)
		if len(got) == 0 && len(c.Out) == 0 {
			continue
		}
		if !equalInts(got, c.Out) {
			t.Errorf("YearsIn(%q)\n got %v\n want %v", c.In, got, c.Out)
		}
	}
}

func TestConferenceHostname(t *testing.T) {
	var cases []hostCase
	load(t, "hostname", &cases)
	now := goldenNow(t)
	for _, c := range cases {
		if got := conf.IsConferenceHostname(c.In, now); got != c.Out {
			t.Errorf("IsConferenceHostname(%q) = %v, want %v", c.In, got, c.Out)
		}
	}
}

func TestURLPredicates(t *testing.T) {
	var cases []predCase
	load(t, "url_predicates", &cases)
	for _, c := range cases {
		if got := conf.IsHTMLURL(c.In); got != c.HTML {
			t.Errorf("IsHTMLURL(%q) = %v, want %v", c.In, got, c.HTML)
		}
		host := hostOf(c.In)
		if got := conf.IsBlockedHost(host); got != c.Blocked {
			t.Errorf("IsBlockedHost(%q) = %v, want %v", host, got, c.Blocked)
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
