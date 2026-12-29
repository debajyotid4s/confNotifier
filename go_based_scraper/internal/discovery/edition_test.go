// The visited-link rule: a visited link is never opened as new again, and a new
// edition is opened once, whether it has its own address or reuses the old one.
package discovery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

var filler = strings.Repeat("Call for papers on photonics and networking in Dhaka. ", 5)

// site serves the given pages by path and 404s the rest.
func site(t *testing.T, pages map[string]string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func htmlPage(title string) string {
	return "<html><title>" + title + "</title><body>" + filler + "</body></html>"
}

func probeSite(t *testing.T, base string, patterns []string, visited map[string]int, st *SourceState) []string {
	t.Helper()
	next := currentYear(nowTime()) + 1
	src := Source{Type: "path_probe", Name: "QPAIN", BaseURL: base, Candidates: patterns,
		ProbeYears: []int{next - 1, next}, VerifyYear: true, DiscoverLinks: true}
	d := NewDiscoveryVisited(visited)
	handlePathProbe(context.Background(), src, d, st, NewTieredProbe(NewFetcherForTest(), nil, true))
	return d.candidates
}

func TestNewEditionOpensOnce(t *testing.T) {
	next := currentYear(nowTime()) + 1
	now, nxt := itoa(next-1), itoa(next)

	t.Run("only the old edition is live", func(t *testing.T) {
		base := site(t, map[string]string{"/": htmlPage("QPAIN " + now)})
		st := &SourceState{}
		if got := probeSite(t, base, []string{""}, map[string]int{base: next - 1}, st); len(got) != 0 {
			t.Errorf("opened %v, want nothing", got)
		}
		if st.LastConfirmedYear == nil || *st.LastConfirmedYear != next-1 {
			t.Errorf("recorded year %v, want %d", st.LastConfirmedYear, next-1)
		}
	})
	t.Run("new edition at its own address", func(t *testing.T) {
		base := site(t, map[string]string{
			"/":             strings.Replace(htmlPage("QPAIN "+now), "</body>", `<a href="/`+nxt+`/">Next</a></body>`, 1),
			"/" + nxt + "/": htmlPage("QPAIN " + nxt),
		})
		visited := map[string]int{base: next - 1}
		got := probeSite(t, base, []string{""}, visited, &SourceState{})
		if want := []string{base + "/" + nxt + "/"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("opened %v, want %v", got, want)
		}
		visited[got[0]] = next - 1
		if again := probeSite(t, base, []string{""}, visited, &SourceState{}); len(again) != 0 {
			t.Errorf("second run opened %v again", again)
		}
	})
	t.Run("new edition at the same address", func(t *testing.T) {
		base := site(t, map[string]string{"/": htmlPage("QPAIN " + nxt)})
		visited := map[string]int{base: next - 1}
		got := probeSite(t, base, []string{""}, visited, &SourceState{})
		if want := []string{"root_year:" + nxt + ":" + base}; !reflect.DeepEqual(got, want) {
			t.Fatalf("opened %v, want %v", got, want)
		}
		visited[got[0]] = next - 1
		if again := probeSite(t, base, []string{""}, visited, &SourceState{}); len(again) != 0 {
			t.Errorf("second run opened %v again", again)
		}
	})
	t.Run("new edition named only in the query", func(t *testing.T) {
		base := site(t, map[string]string{"/index.php?year=" + nxt: htmlPage("ICCIT " + nxt)})
		visited := map[string]int{base + "/index.php?year=" + now: next - 1}
		got := probeSite(t, base, []string{"/{year}/", "/index.php?year={year}"}, visited, &SourceState{})
		if want := []string{"root_year:" + nxt + ":" + base + "/index.php?year=" + nxt}; !reflect.DeepEqual(got, want) {
			t.Errorf("opened %v, want %v", got, want)
		}
	})
}

func TestUnreachableSiteConfirmsNothing(t *testing.T) {
	st := &SourceState{}
	if got := probeSite(t, site(t, nil), []string{"/{year}/", ""}, nil, st); len(got) != 0 || st.LastConfirmedYear != nil {
		t.Errorf("a site with no pages gave candidates %v, year %v", got, st.LastConfirmedYear)
	}
}

func TestSourceWithoutPatternsUsesBasePage(t *testing.T) {
	year := itoa(currentYear(nowTime()))
	base := site(t, map[string]string{"/": htmlPage("QPAIN " + year)})
	if got := probeSite(t, base, nil, nil, &SourceState{}); len(got) != 1 {
		t.Errorf("candidates = %v, want the base page", got)
	}
}

func TestForgetFutureYear(t *testing.T) {
	now := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	for year, kept := range map[int]bool{2026: true, 2027: false} {
		st := &SourceState{LastConfirmedYear: ptr(year)}
		forgetFutureYear(st, now)
		if (st.LastConfirmedYear != nil) != kept {
			t.Errorf("year %d kept = %v, want %v", year, !kept, kept)
		}
	}
}

func TestRestingHomepage(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		st   *SourceState
		want bool
	}{
		{"never tried", nil, false},
		{"failed twice", &SourceState{ConsecutiveFail: 2, UpdatedAt: now.Add(-time.Hour)}, false},
		{"keeps failing, tried today", &SourceState{ConsecutiveFail: 16, UpdatedAt: now.Add(-6 * time.Hour)}, true},
		{"keeps failing, tried yesterday", &SourceState{ConsecutiveFail: 16, UpdatedAt: now.Add(-24 * time.Hour)}, false},
		{"recovered", &SourceState{UpdatedAt: now}, false},
	}
	for _, c := range cases {
		if got := restingHomepage(c.st, now); got != c.want {
			t.Errorf("%s: resting = %v, want %v", c.name, got, c.want)
		}
	}
}
