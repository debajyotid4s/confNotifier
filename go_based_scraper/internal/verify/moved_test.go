package verify

import (
	"context"
	"testing"
	"time"

	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// icfmucc.netlify.app died; the conference lives on at icfmucc.iiuc.ac.bd.
func TestReExtractFollowsMovedSite(t *testing.T) {
	const dead, moved = "https://icfmucc.netlify.app/", "https://icfmucc.iiuc.ac.bd/"
	date := "2027-01-26"
	row := store.VerificationRow{Title: "3rd International Conference (ICFMUCC-2027)", Website: dead, RawSource: dead, DateStart: &date}
	for year, want := range map[string]string{"2027": moved, "2029": ""} {
		v := &Verifier{nowf: time.Now, extract: &fakeExtractor{
			byURL: map[string]extract.ExtractResult{
				dead:  {"is_conference": false},
				moved: {"is_conference": true, "confidence": 0.9, "date_start": year + "-01-26"},
			}},
			moved: func(_ context.Context, name string) ([]string, error) {
				if name != "icfmucc" {
					t.Errorf("searched for %q", name)
				}
				return []string{dead, moved}, nil
			}}
		if _, used, _ := v.reExtract(context.Background(), row, nil); used != want {
			t.Errorf("edition %s: used %q, want %q", year, used, want)
		}
	}
}

func TestSiteNameIgnoresGenericHosts(t *testing.T) {
	for _, c := range []struct{ title, website, want string }{
		{"ICFMUCC-2027", "https://www.icfmucc.netlify.app", "icfmucc"},
		{"Annual Conference 2027", "https://conference.rub.ac.bd", ""},
		{"NSysS 2026", "https://cse.buet.ac.bd/nsyss2026/", ""},
	} {
		if got := siteName(store.VerificationRow{Title: c.title, Website: c.website}); got != c.want {
			t.Errorf("%s: name = %q, want %q", c.website, got, c.want)
		}
	}
}
