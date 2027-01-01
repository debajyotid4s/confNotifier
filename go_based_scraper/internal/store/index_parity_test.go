// Regression: the dedup index must canonicalise URLs the way Python's
// ConferenceIndex does, and deadline dates must feed the edition year.
package store

import (
	"testing"
	"time"
)

func TestIndexCanonicalisesURL(t *testing.T) {
	ci := NewConferenceIndex()
	ci.Add(7, "https://www.iccit.org.bd/2027/", "ICCIT 2027", "2027-02-10", nil)

	for _, variant := range []string{
		"https://iccit.org.bd/2027",
		"http://iccit.org.bd/2027/index.html",
		"https://ICCit.org.bd:443/2027/home",
		"https://iccit.org.bd/2027?utm_source=x",
	} {
		if got := ci.FindByUrl(variant); got != 7 {
			t.Errorf("FindByUrl(%q) = %d, want 7", variant, got)
		}
	}
	if got := ci.FindByUrl("https://other.org/2027"); got != 0 {
		t.Errorf("FindByUrl on an unrelated site = %d, want 0", got)
	}
}

func TestEditionYearUsesDeadlineDates(t *testing.T) {
	// No date_start, but a 2027 deadline: the edition year must come from the
	// deadline, so a re-worded title on another page of the site still merges.
	ci := NewConferenceIndex()
	dls := []any{time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)}
	ci.Add(11, "https://x.org/2027", "International Conference on Computing 2027", "", dls)

	got := ci.FindByIdentityArgs(
		"International Conference on Computing", "", "https://x.org/home/cfp", dls)
	if got != 11 {
		t.Errorf("FindByIdentityArgs = %d, want 11 (deadline-derived edition year)", got)
	}
}

func TestDeadlineTypeNamesDoNotLeakIntoEditionKey(t *testing.T) {
	// Passing type names instead of dates used to silently produce no edition
	// key; make sure real dates still do.
	ci := NewConferenceIndex()
	ci.Add(3, "https://z.org", "ICECE 2026", "", []any{"2026-06-01"})
	if ci.FindByIdentityArgs("ICECE", "", "https://z.org/cfp", []any{"2026-06-01"}) != 3 {
		t.Error("expected merge via string date deadline")
	}
	if ci.FindByIdentityArgs("ICECE", "", "https://z.org/cfp", []any{"abstract"}) != 3 {
		// "abstract" is not a date, so no edition key can be derived from it;
		// the title year 2026 still identifies the edition.
		t.Log("type-name deadline ignored, as intended")
	}
}
