// Tests for edition identity and ConferenceIndex.
package conf

import (
	"testing"
	"time"
)

func TestEditionYear(t *testing.T) {
	d2027 := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	dl := []time.Time{time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)}

	if got := EditionYear("ICCIT 2026", "", d2027, nil); got != 2027 {
		t.Errorf("EditionYear date_start = %d, want 2027", got)
	}
	if got := EditionYear("ICCIT", "", time.Time{}, dl); got != 2027 {
		t.Errorf("EditionYear deadline = %d, want 2027", got)
	}
	if got := EditionYear("ICCIT 2027", "", time.Time{}, nil); got != 2027 {
		t.Errorf("EditionYear title = %d, want 2027", got)
	}
	if got := EditionYear("ICCIT", "https://iccit.org.bd/2027/", time.Time{}, nil); got != 2027 {
		t.Errorf("EditionYear website = %d, want 2027", got)
	}
	if got := EditionYear("ICCIT", "", time.Time{}, nil); got != 0 {
		t.Errorf("EditionYear unknown = %d, want 0", got)
	}
}
