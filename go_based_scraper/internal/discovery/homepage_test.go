package discovery

import (
	"strings"
	"testing"
)

// TestExtractAnchorsHandlesUnquotedHref is the regression for the regex parser:
// `<a href=/conf-2027/>` never matched, so those links were invisible.
func TestExtractAnchorsHandlesUnquotedHref(t *testing.T) {
	body := `<html><body>
		<a href=/conf-2027/>unquoted</a>
		<a class=x href='single/quoted.html'>single</a>
		<a HREF="https://other.example/cfp?a=1&amp;b=2">caps + entity</a>
		<a href="#top">fragment</a>
		<a href="javascript:void(0)">js</a>
	</body></html>`

	got := extractAnchors(body, "https://dept.example/news/")
	want := []string{
		"https://dept.example/conf-2027/",
		"https://dept.example/news/single/quoted.html",
		"https://other.example/cfp?a=1&b=2",
	}
	if len(got) != len(want) {
		t.Fatalf("anchors=%v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("anchor[%d]=%q want %q", i, got[i], want[i])
		}
	}
}

// TestClassifyAnchorsCountsMatches keeps the change detector's signal aligned
// with what discovery actually accepted.
func TestClassifyAnchorsCountsMatches(t *testing.T) {
	body := `<a href="https://dept.example/international-conference-on-ai-2027/">cfp</a>
		<a href="https://dept.example/about">about</a>`
	anchors, matched := classifyAnchors(body, "https://dept.example/")
	if matched != len(anchors) {
		t.Fatalf("matched=%d but %d anchors returned", matched, len(anchors))
	}
	if matched != 1 {
		t.Fatalf("matched=%d want 1 conference link (got %v)", matched, anchors)
	}
}

// TestURLVariantsPrefersRemembered URL, then www, then bare host.
func TestURLVariants(t *testing.T) {
	got := urlVariants("kuet.ac.bd", "https://kuet.ac.bd/home")
	want := []string{"https://kuet.ac.bd/home", "https://www.kuet.ac.bd", "https://kuet.ac.bd", "http://www.kuet.ac.bd"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("variants=%v want %v", got, want)
	}
	if dup := urlVariants("kuet.ac.bd", "https://www.kuet.ac.bd"); len(dup) != 3 {
		t.Fatalf("variants=%v want duplicates removed", dup)
	}
}

// TestNextDomainState mirrors the Python state machine: a median baseline once
// there are three positive runs, and a flag on the second consecutive zero.
func TestNextDomainState(t *testing.T) {
	history := []int{4, 6, 5}
	baseline := 0
	zeros := 0
	history, baseline, zeros, flagged := nextDomainState(history, baseline, zeros, 0)
	if flagged {
		t.Fatal("flagged on the first zero run")
	}
	if baseline != 5 {
		t.Fatalf("baseline=%d want median 5", baseline)
	}
	history, baseline, zeros, flagged = nextDomainState(history, baseline, zeros, 0)
	if !flagged || baseline != 5 || zeros != 2 {
		t.Fatalf("second zero: flagged=%v baseline=%d zeros=%d, want true/5/2", flagged, baseline, zeros)
	}
	_, _, zeros, flagged = nextDomainState(history, baseline, zeros, 3)
	if flagged || zeros != 0 {
		t.Fatalf("recovery: flagged=%v zeros=%d, want false/0", flagged, zeros)
	}
}

// TestNextDomainStateNeedsBaseline: a domain that never had links is not
// "flagged"; it was simply never a source.
func TestNextDomainStateNeedsBaseline(t *testing.T) {
	history, baseline, zeros, flagged := nextDomainState(nil, 0, 0, 0)
	history, baseline, zeros, flagged = nextDomainState(history, baseline, zeros, 0)
	if flagged {
		t.Fatalf("flagged without a positive baseline (zeros=%d)", zeros)
	}
}

// TestHostOf strips scheme, path and www so the state keys match the Python
// domain keys.
func TestHostOf(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"https://du.ac.bd", "du.ac.bd"},
		{"https://www.kuet.ac.bd/news/", "kuet.ac.bd"},
		{"", ""},
	} {
		if got := hostOf(tc.in); got != tc.want {
			t.Errorf("hostOf(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}
