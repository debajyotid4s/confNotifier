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

// ConferenceRow represents a conference row returned by the DB.
type ConferenceRow struct {
	ID          int
	Title       string
	DateStart   string
	DateEnd     *string
	City        *string
	Country     string
	Website     string
	Organizer   *string
	Category    *string
	Description *string
}

// ConferenceIndex holds the in-memory dedup index.
type ConferenceIndex struct {
	ByURL     map[string]int // website -> conference_id
	ByEdition map[string]int // edition_key -> conference_id
}

// NewConferenceIndex creates an empty index.
func NewConferenceIndex() *ConferenceIndex {
	return &ConferenceIndex{
		ByURL:     make(map[string]int),
		ByEdition: make(map[string]int),
	}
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
	if key := confEditionKey(website, title, dateStart, deadlines); key != "" {
		if _, ok := ci.ByEdition[key]; !ok {
			ci.ByEdition[key] = id
		}
	}
}

// FindByIdentityArgs returns the existing conference id for this title+edition,
// or 0. Uses the canonical conf.EditionKey so it matches Python's
// find_by_identity. Deadlines are parsed so they participate in the year key.
func (ci *ConferenceIndex) FindByIdentityArgs(title, dateStart, website string, deadlines []any) int {
	key := confEditionKey(website, title, dateStart, deadlines)
	if key == "" {
		return 0
	}
	return ci.ByEdition[key]
}

// confEditionKey builds the canonical edition key from loosely-typed inputs
// (DB strings / extraction values) so indexing and lookup agree.
func confEditionKey(website, title, dateStart string, deadlines []any) string {
	ds := conf.CoerceDate(dateStart)
	var dls []time.Time
	for _, d := range deadlines {
		if t := conf.CoerceDate(d); !t.IsZero() {
			dls = append(dls, t)
		}
	}
	return conf.EditionKey(title, ds, website, dls)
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

// FindByIdentity returns the conference id for an edition key, or 0 if absent.
func (ci *ConferenceIndex) FindByIdentity(key string) int {
	return ci.ByEdition[key]
}

func editionKey(website, title, dateStart string) string {
	return website + "|" + title + "|" + dateStart
}
