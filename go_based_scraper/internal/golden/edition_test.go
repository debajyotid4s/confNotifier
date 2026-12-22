package golden

import (
	"testing"
	"time"

	"confnotifier/internal/conf"
)

type editionCase struct {
	In struct {
		Title     string   `json:"title"`
		DateStart *string  `json:"date_start"`
		Website   *string  `json:"website"`
		Deadlines []string `json:"deadlines"`
	} `json:"in"`
	Year *int    `json:"year"`
	Key  *string `json:"key"`
}

type dateCase struct {
	In  any     `json:"in"`
	Out *string `json:"out"`
}

func TestEdition(t *testing.T) {
	var cases []editionCase
	load(t, "edition", &cases)
	for i, c := range cases {
		start := time.Time{}
		if c.In.DateStart != nil {
			if d := conf.CoerceDate(*c.In.DateStart); !d.IsZero() {
				start = d
			}
		}
		website := ""
		if c.In.Website != nil {
			website = *c.In.Website
		}
		var dls []time.Time
		for _, raw := range c.In.Deadlines {
			if d := conf.CoerceDate(raw); !d.IsZero() {
				dls = append(dls, d)
			}
		}
		if got := conf.EditionYear(c.In.Title, website, start, dls); !sameYear(got, c.Year) {
			t.Errorf("case %d EditionYear(%q) = %d, want %v", i, c.In.Title, got, derefInt(c.Year))
		}
		gotKey := conf.EditionKey(c.In.Title, start, website, dls)
		wantKey := ""
		if c.Key != nil {
			wantKey = *c.Key
		}
		if gotKey != wantKey {
			t.Errorf("case %d EditionKey(%q)\n got %q\n want %q", i, c.In.Title, gotKey, wantKey)
		}
	}
}

func TestCoerceDate(t *testing.T) {
	var cases []dateCase
	load(t, "coerce_date", &cases)
	for _, c := range cases {
		got := conf.CoerceDate(c.In)
		if got.IsZero() {
			if c.Out != nil {
				t.Errorf("CoerceDate(%v) = zero, want %q", c.In, *c.Out)
			}
			continue
		}
		if c.Out == nil {
			t.Errorf("CoerceDate(%v) = %s, want nil", c.In, got.Format("2006-01-02"))
			continue
		}
		if got.Format("2006-01-02") != *c.Out {
			t.Errorf("CoerceDate(%v)\n got %s\n want %q", c.In, got.Format("2006-01-02"), *c.Out)
		}
	}
}

func sameYear(got int, want *int) bool {
	if want == nil {
		return got == 0
	}
	return got == *want
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// deadlineWithin mirrors the pipeline's notify-window predicate so the
// divergence test can assert the exact semantics without importing the
// pipeline (which would create an import cycle in the golden package).
func deadlineWithin(extraction map[string]any, days int, now time.Time) bool {
	for _, typ := range conf.SubmissionTypes {
		d := conf.CoerceDate(extraction[typ+"_deadline"])
		if d.IsZero() {
			continue
		}
		elapsed := d.Sub(now).Hours() / 24
		if elapsed >= 0 && elapsed <= float64(days) {
			return true
		}
	}
	return false
}
