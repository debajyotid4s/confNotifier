// Combining what a conference's addresses say.
package verify

import (
	"net/url"
	"strings"
	"time"

	"confnotifier/internal/conf"
	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// mergePage adds a second page's findings to the first one's. A notice that was
// never updated must not hide an extension on the conference's own site, so the
// later deadline wins, whichever page shows it. It returns the page the deadlines
// came from.
func mergePage(into extract.ExtractResult, intoURL string, page extract.ExtractResult, pageURL string, now time.Time) string {
	from := intoURL
	for _, typ := range conf.DeadlineTypes {
		field := typ + "_deadline"
		if ok, _ := conf.ValidateDeadlineContext(typ, ctxStr(page[field+"_context"])); !ok {
			continue
		}
		later := conf.CoerceDate(page[field])
		if later.IsZero() {
			continue
		}
		had := conf.CoerceDate(into[field])
		if ok, _ := conf.ValidateDeadlineContext(typ, ctxStr(into[field+"_context"])); ok && !later.After(had) {
			continue
		}
		for _, suffix := range []string{"", "_context", "_label"} {
			into[field+suffix] = page[field+suffix]
		}
		from = pageURL
	}
	if page["date_start"] != nil {
		for _, field := range []string{"date_start", "date_end", "title"} {
			into[field] = page[field]
		}
	}
	conf.SanitizeDates(into, now)
	return from
}

// ownPage reports whether page is on the conference's own website, not a notice
// elsewhere: only its own site may change a conference's name and dates.
func ownPage(row store.VerificationRow, page string) bool {
	a, errA := url.Parse(row.Website)
	b, errB := url.Parse(page)
	return errA == nil && errB == nil &&
		strings.TrimPrefix(strings.ToLower(a.Hostname()), "www.") == strings.TrimPrefix(strings.ToLower(b.Hostname()), "www.")
}
