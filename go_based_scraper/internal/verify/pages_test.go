package verify

import (
	"context"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// The notice a conference was found on is often never updated. Its own site must
// be read too, and only its own site may change the conference's name and dates.
func TestRecheckReadsBothPages(t *testing.T) {
	const notice, site = "https://www.kuet.ac.bd/notice/12", "https://iconf.example/"
	start := "2027-04-08"
	row := store.VerificationRow{Title: "ICONF 2027", Website: site, RawSource: notice, DateStart: &start}
	page := func(date, title, deadline string) extract.ExtractResult {
		return extract.ExtractResult{"is_conference": true, "confidence": 0.9, "date_start": date,
			"title": title, "full_paper_deadline": deadline, "full_paper_deadline_context": "Full paper submission"}
	}
	for _, c := range []struct {
		name                   string
		notice, site           extract.ExtractResult
		deadline, date, source any
	}{
		{"extended on its own site", page(start, "old", "2027-01-10"), page("2027-04-20", "ICONF", "2027-01-25"), "2027-01-25", "2027-04-20", site},
		{"extended in the notice", page("2027-05-05", "old", "2027-01-25"), page(start, "ICONF", "2027-01-10"), "2027-01-25", start, notice},
		{"site gives nothing", page("2027-05-05", "old", "2027-01-10"), extract.ExtractResult{"is_conference": false}, "2027-01-10", nil, notice},
	} {
		v := &Verifier{nowf: func() time.Time { return time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC) },
			extract: &fakeExtractor{byURL: map[string]extract.ExtractResult{notice: c.notice, site: c.site}}}
		got, used, err := v.reExtract(context.Background(), row, nil)
		if err != nil || got == nil {
			t.Fatalf("%s: %v %v", c.name, got, err)
		}
		if got["full_paper_deadline"] != c.deadline || got["date_start"] != c.date || used != c.source {
			t.Errorf("%s: deadline %v, start %v from %s; want %v, %v from %v", c.name,
				got["full_paper_deadline"], got["date_start"], used, c.deadline, c.date, c.source)
		}
	}
}

func TestCandidateURLsReadsOnePageOnce(t *testing.T) {
	if got := candidateURLs("https://icfmucc.netlify.app/", "https://www.icfmucc.netlify.app"); len(got) != 1 {
		t.Errorf("the same page is read %d times: %v", len(got), got)
	}
}
