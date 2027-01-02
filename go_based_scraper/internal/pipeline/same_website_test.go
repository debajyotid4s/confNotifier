package pipeline

import (
	"context"
	"testing"
	"time"

	"confnotifier/internal/store"
)

// Most conferences keep their website and only change what is on it. A new edition
// used to be read, paid for and then dropped, because its website was saved already.
func TestNewEditionOnSavedWebsite(t *testing.T) {
	const site = "https://icxyz.org.bd"
	type saved struct{ title, start string }
	for _, tt := range []struct {
		why             string
		saved           []saved
		title, start    string
		abstract, paper string
		want            Outcome
	}{
		{"the next edition", []saved{{"ICXYZ 2026", "2026-12-10"}}, "ICXYZ 2027", "2027-12-09", "2027-06-01", "", Saved},
		{"the next edition, no year in its title", []saved{{"8th ICXYZ", "2026-12-10"}}, "9th ICXYZ", "2027-12-09", "", "2027-08-01", Saved},
		{"the next edition, conference date not announced", []saved{{"ICXYZ 2026", "2026-12-10"}}, "ICXYZ 2027", "", "2027-06-01", "", Saved},
		{"held in January, deadlines the year before, date not announced", []saved{{"ICXYZ 2027", "2027-01-28"}}, "ICXYZ 2028", "", "2027-08-01", "", Saved},
		{"the same edition", []saved{{"ICXYZ 2027", "2027-12-09"}}, "ICXYZ 2027", "2027-12-09", "2027-06-01", "", DuplicateURL},
		{"the same edition, two are saved", []saved{{"ICXYZ 2027", "2027-12-09"}, {"ICXYZ 2026", "2026-12-10"}}, "ICXYZ 2027", "2027-12-09", "2027-06-01", "", DuplicateURL},
		{"no year anywhere", []saved{{"ICXYZ 2026", "2026-12-10"}}, "ICXYZ", "", "", "", DuplicateURL},
		{"a January conference, only its deadline is on the page", []saved{{"ICXYZ 2028", "2028-01-06"}}, "9th ICXYZ", "", "2027-08-02", "", DuplicateURL},
		{"an old edition without a date", []saved{{"ICXYZ 2027", "2027-12-09"}}, "ICXYZ 2025", "", "", "", DuplicateURL},
	} {
		index := store.NewConferenceIndex()
		for i, s := range tt.saved {
			index.Add(321123+i, site+"/", s.title, s.start, nil)
		}
		read := map[string]any{"is_conference": true, "confidence": 0.95, "title": tt.title, "website": site}
		for key, date := range map[string]string{"date_start": tt.start, "abstract_deadline": tt.abstract, "full_paper_deadline": tt.paper} {
			if date != "" {
				read[key] = date
			}
		}
		fs := &fakeStore{}
		cp := NewCandidateProcessor(fs, index, nil, nil, nil, &readAs{conference: read}, &RunStats{}, nil)
		cp.nowf = func() time.Time { return time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC) }
		_, outcome := cp.Process(context.Background(), site+"/icxyz-call-for-papers")
		if outcome != tt.want || (outcome == Saved) != (len(fs.saved) == 1) {
			t.Errorf("%s: outcome %v, saved %d, want %v", tt.why, outcome, len(fs.saved), tt.want)
			continue
		}
		if outcome != Saved {
			continue
		}
		// A second page of the same new edition, later in the run.
		if _, again := cp.Process(context.Background(), site+"/icxyz-important-dates"); again != DuplicateURL || len(fs.saved) != 1 {
			t.Errorf("%s, second page: outcome %v, saved %d, want %v and one save", tt.why, again, len(fs.saved), DuplicateURL)
		}
	}
}
