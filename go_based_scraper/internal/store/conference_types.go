// Conference types and dedup index.
package store

import (
	"time"

	"confnotifier/internal/conf"
)

// DeadlineTypes are the deadline kinds tracked in the DB.
var DeadlineTypes = []string{
	"abstract", "full_paper", "notification_of_acceptance",
	"camera_ready", "registration",
}

// ConferenceIndex holds the in-memory dedup index.
type ConferenceIndex struct {
	ByURL    map[string]int // website -> conference_id
	editions []edition      // in the order they were saved
}

// maxDaysApart is how far the start dates of one conference can differ between two
// websites. Two conferences that share a short name and a year, such as ICPS of SUST
// and ICPS of North South University, are usually months apart.
const maxDaysApart = 14

// edition is what tells one conference from another.
type edition struct {
	id        int
	shortName string
	titleKey  string
	year      int
	website   string
	host      string
	start     time.Time // zero when unknown
}

func newEdition(website, title, dateStart string, deadlines []any) edition {
	start := conf.CoerceDate(dateStart)
	var dls []time.Time
	for _, d := range deadlines {
		if t := conf.CoerceDate(d); !t.IsZero() {
			dls = append(dls, t)
		}
	}
	return edition{
		shortName: conf.ShortName(title, website),
		titleKey:  conf.TitleKey(title),
		year:      conf.EditionYear(title, website, start, dls),
		website:   conf.CanonicalURL(website),
		host:      conf.SiteHost(website),
		start:     start,
	}
}

// sameNameAndYear is needed, but not enough, for two editions to be one.
func (e edition) sameNameAndYear(o edition) bool {
	return e.year != 0 && e.year == o.year &&
		(e.shortName != "" && e.shortName == o.shortName || e.titleKey != "" && e.titleKey == o.titleKey)
}

func (e edition) sameSite(o edition) bool { return e.host != "" && e.host == o.host }

func (e edition) closeTo(o edition) bool {
	return !e.start.IsZero() && !o.start.IsZero() && e.start.Sub(o.start).Abs() <= maxDaysApart*24*time.Hour
}

// newEditionOf reports whether a page that names a saved conference's website is
// about another edition of it: the page gives another year. A page without the
// conference's date has to give a later year, since its deadline is often in the year
// before the conference. Two editions without a date cannot both be saved under one
// website.
func (e edition) newEditionOf(saved edition) bool {
	if e.start.IsZero() {
		return !saved.start.IsZero() && e.year > saved.year
	}
	return saved.year != 0 && e.year != saved.year
}

// NewConferenceIndex creates an empty index.
func NewConferenceIndex() *ConferenceIndex {
	return &ConferenceIndex{ByURL: make(map[string]int)}
}

// Add adds a conference to the index.
//
// The website is canonicalised, matching Python's ConferenceIndex.add, which
// keys by_url on canonical_url(website). Without this, the same page reached
// through a different spelling (http vs https, www., trailing slash, tracking
// parameter) looks like a new conference and costs a duplicate LLM call.
func (ci *ConferenceIndex) Add(id int, website, title, dateStart string, deadlines []any) {
	if website != "" {
		ci.ByURL[conf.CanonicalURL(website)] = id
	}
	e := newEdition(website, title, dateStart, deadlines)
	e.id = id
	ci.editions = append(ci.editions, e)
}

// FindByIdentityArgs returns the id of the saved conference that this one is, or 0.
// It is the same conference when the short name and the year are the same, and also
// the website's host, or else the start dates, give or take two weeks. In doubt it
// is a new one: a double can be seen and removed, a conference merged into another
// one is gone.
func (ci *ConferenceIndex) FindByIdentityArgs(title, dateStart, website string, deadlines []any) int {
	e := newEdition(website, title, dateStart, deadlines)
	for _, same := range []func(edition) bool{e.sameSite, e.closeTo} {
		for _, saved := range ci.editions {
			if e.sameNameAndYear(saved) && same(saved) {
				return saved.id
			}
		}
	}
	return 0
}

// HasEdition reports whether the conference on a page is saved under the website that
// the page names. Without a year on the page it counts as saved: that is mostly a
// subpage of the saved conference.
func (ci *ConferenceIndex) HasEdition(title, dateStart, website string, deadlines []any) bool {
	e := newEdition(website, title, dateStart, deadlines)
	for _, saved := range ci.editions {
		if e.website != "" && e.website == saved.website && !e.newEditionOf(saved) {
			return true
		}
	}
	return false
}

// Len returns how many conferences are in the dedup index.
func (ci *ConferenceIndex) Len() int {
	return len(ci.ByURL)
}

// FindByUrl returns the conference id for a website, or 0 if absent.
// Keys are canonical, so the lookup canonicalises too (Python's find_by_url).
func (ci *ConferenceIndex) FindByUrl(website string) int {
	if website == "" {
		return 0
	}
	return ci.ByURL[conf.CanonicalURL(website)]
}
