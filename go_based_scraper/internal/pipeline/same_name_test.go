package pipeline

import (
	"context"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// readAs is a page that the model reads as this conference.
type readAs struct {
	fakeExtractor
	conference map[string]any
}

func (r *readAs) ExtractConferences(context.Context, string, string, map[string]any, time.Time, *extract.Client) (extract.ExtractResult, error) {
	return r.conference, nil
}

// SUST's International Conference of Physical Sciences and North South University's
// on Pharmaceutical Sciences are both called ICPS. The second one used to be merged
// into the first.
func TestConferencesWithOneShortNameStayApart(t *testing.T) {
	index := store.NewConferenceIndex()
	index.Add(321123, "https://icps2027.sust.edu", "International Conference of Physical Sciences (ICPS) 2027", "2027-12-10", nil)
	for _, tt := range []struct {
		why, title, website, start string
		want                       Outcome
	}{
		{"another ICPS", "International Conference on Pharmaceutical Sciences (ICPS) 2027", "https://www.icps-nsu.com/cfp", "2027-10-10", Saved},
		{"the same ICPS on a second website", "ICPS 2027", "https://icps-sust.org/cfp", "2027-12-10", DuplicateEdition},
	} {
		fs := &fakeStore{}
		page := &readAs{conference: map[string]any{
			"is_conference": true, "confidence": 0.95, "title": tt.title, "website": tt.website, "date_start": tt.start,
			"abstract_deadline": "2027-08-01", "abstract_deadline_context": "Abstract submission: 1 August 2027",
		}}
		cp := NewCandidateProcessor(fs, index, nil, nil, nil, page, &RunStats{}, nil)
		cp.nowf = func() time.Time { return time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC) }
		if _, outcome := cp.Process(context.Background(), tt.website); outcome != tt.want || len(fs.saved) != 1 {
			t.Errorf("%s: outcome %v, saved %d, want %v and one save", tt.why, outcome, len(fs.saved), tt.want)
		}
	}
}
