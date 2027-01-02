//go:build integration

package store

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// numberedConference is a conference on a website of its own, removed after the test.
func numberedConference(t *testing.T, p *Pool, name string) map[string]any {
	t.Helper()
	site := "https://" + name + ".number.test"
	remove := func() { _, _ = p.Exec(context.Background(), "DELETE FROM conferences WHERE website = $1", site) }
	remove()
	t.Cleanup(remove)
	return map[string]any{"title": strings.ToUpper(name) + " 2027", "website": site, "date_start": "2027-05-01"}
}

func TestEveryConferenceGetsTheNextNumber(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close) // after the rows are removed
	first := saveTestConference(t, p, numberedConference(t, p, "icnuma"))
	if first < FirstConferenceNumber || first > 999999 {
		t.Fatalf("number %d, want six digits from %d on", first, FirstConferenceNumber)
	}
	var code string
	if err := p.QueryRow(ctx, "SELECT code FROM conferences WHERE id = $1", first).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if want := "icnuma:2027:" + strconv.Itoa(first); code != want {
		t.Errorf("code %q, want %q", code, want)
	}

	// Saved again: the same conference, no new number, and nothing it knew is lost.
	again, err := SaveConference(ctx, p, map[string]any{
		"title": "ICNUMA 2027", "website": "https://icnuma.number.test", "date_start": "2027-05-01", "city": "Dhaka"}, 0)
	if err != nil || again.WasInserted || again.ConfID != first {
		t.Fatalf("second save: %+v, %v", again, err)
	}
	if _, err := SaveConference(ctx, p, map[string]any{
		"title": "ICNUMA 2027", "website": "https://icnuma.number.test", "date_start": "2027-05-01"}, 0); err != nil {
		t.Fatal(err)
	}
	var city string
	if err := p.QueryRow(ctx, "SELECT city FROM conferences WHERE id = $1", first).Scan(&city); err != nil || city != "Dhaka" {
		t.Errorf("city %q after a thin save, %v", city, err)
	}

	// A save that fails takes no number.
	broken := numberedConference(t, p, "icnumb")
	broken["date_start"] = "2027-13-45"
	if _, err := SaveConference(ctx, p, broken, 0); err == nil {
		t.Fatal("a wrong date was saved")
	}
	broken = numberedConference(t, p, "icnumb")
	broken["abstract_deadline"] = "not a date"
	if _, err := SaveConference(ctx, p, broken, 0); err == nil {
		t.Fatal("a wrong deadline was saved")
	}
	second := saveTestConference(t, p, numberedConference(t, p, "icnumc"))
	if second != first+1 {
		t.Errorf("next number %d, want %d", second, first+1)
	}

	// The number of a deleted conference is not used again.
	if _, err := p.Exec(ctx, "DELETE FROM conferences WHERE id = $1", second); err != nil {
		t.Fatal(err)
	}
	if third := saveTestConference(t, p, numberedConference(t, p, "icnumd")); third != second+1 {
		t.Errorf("after a deletion: %d, want %d", third, second+1)
	}
}

func TestSavesAtTheSameTimeGetDifferentNumbers(t *testing.T) {
	p := testPool(t)
	t.Cleanup(p.Close) // after the rows are removed
	const n = 20
	confs := make([]map[string]any, n)
	for i := range confs {
		confs[i] = numberedConference(t, p, fmt.Sprintf("icpar%c", 'a'+i))
	}
	numbers := make([]int, n)
	var wg sync.WaitGroup
	for i := range confs {
		wg.Go(func() {
			res, err := SaveConference(context.Background(), p, confs[i], 0)
			if err != nil {
				t.Error(err)
				return
			}
			numbers[i] = res.ConfID
		})
	}
	wg.Wait()
	slices.Sort(numbers)
	for i, got := range numbers {
		if got != numbers[0]+i {
			t.Fatalf("numbers %v: a gap or a double", numbers)
		}
	}
}

// ICPS of SUST and ICPS of North South University, 2026: the real pair.
func TestTwoConferencesWithOneShortName(t *testing.T) {
	ctx := context.Background()
	p := testPool(t)
	t.Cleanup(p.Close) // after the rows are removed
	sust := numberedConference(t, p, "icps-sust")
	sust["title"], sust["date_start"], sust["city"] = "International Conference of Physical Sciences (ICPS) 2026", "2026-12-10", "Sylhet"
	nsu := numberedConference(t, p, "icps-nsu")
	nsu["title"], nsu["date_start"], nsu["city"] = "International Conference on Pharmaceutical Sciences (ICPS) 2026", "2026-10-10", "Dhaka"

	a := saveTestConference(t, p, sust)
	index, err := LoadConferenceIndex(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	found := index.FindByIdentityArgs(nsu["title"].(string), "2026-10-10", nsu["website"].(string), nil)
	res, err := SaveConference(ctx, p, nsu, found)
	if err != nil || !res.WasInserted || res.ConfID != a+1 {
		t.Fatalf("the second ICPS: %+v, %v (found %d)", res, err, found)
	}
	var codes []string
	if err := p.QueryRow(ctx, "SELECT array_agg(code || ' ' || city ORDER BY id) FROM conferences WHERE id = ANY($1)", []int{a, a + 1}).Scan(&codes); err != nil {
		t.Fatal(err)
	}
	if want := []string{fmt.Sprintf("icps:2026:%d Sylhet", a), fmt.Sprintf("icps:2026:%d Dhaka", a+1)}; !slices.Equal(codes, want) {
		t.Errorf("saved %v, want %v", codes, want)
	}
}
