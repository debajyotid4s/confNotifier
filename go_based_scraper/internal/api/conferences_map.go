package api

import (
	"confnotifier/internal/store"
	"fmt"
	"strconv"
)

// mapConferenceRows maps projected rows to the response contract, resolving
// bookmark state in a single query when a user id is supplied. When withBookmark
// is false (the by-id read for an anonymous caller) the bookmarked key is omitted
// entirely, matching the Python response. Nullable columns serialise to JSON null
// (via optStr), never "", so the shape matches the Python contract.
func (s *Server) mapConferenceRows(rows []conferenceRow, userID string, withBookmark bool) []map[string]any {
	if len(rows) == 0 {
		return []map[string]any{}
	}
	today := nowDate()
	marks := bookmarkedIDs(s.pool, userID, rows)
	out := make([]map[string]any, 0, len(rows))
	for _, c := range rows {
		mark := any(nil)
		if userID != "" {
			mark = marks[c.id]
		}
		m := map[string]any{
			"id":                  c.id,
			"name":                c.title,
			"start_date":          optStr(c.dateStart),
			"end_date":            optStr(c.dateEnd),
			"status":              optStr(deadlineStatus(soonest(c.abstractDeadline, c.fullPaperDeadline), today)),
			"website":             optStr(c.website),
			"location":            optStr(c.city),
			"organizer":           optStr(c.organizer),
			"category":            optStr(c.category),
			"abstract_deadline":   optStr(c.abstractDeadline),
			"full_paper_deadline": optStr(c.fullPaperDeadline),
			"description":         optStr(c.description),
		}
		if withBookmark {
			m["bookmarked"] = mark
		}
		out = append(out, m)
	}
	return out
}

// bookmarkedIDs returns the set of bookmarked conference ids for a user, or nil
// when anonymous.
func bookmarkedIDs(p *store.Pool, userID string, rows []conferenceRow) map[int]bool {
	if userID == "" {
		return nil
	}
	ids := make([]int, 0, len(rows))
	for _, c := range rows {
		ids = append(ids, c.id)
	}
	bs, err := store.BookmarkedIDs(p, userID, ids)
	if err != nil || len(bs) == 0 {
		return map[int]bool{}
	}
	return bs
}

// soonest returns the earliest of two deadline strings, or "".
func soonest(a, b string) string {
	best := ""
	for _, d := range [2]string{a, b} {
		if d == "" {
			continue
		}
		if best == "" || d < best {
			best = d
		}
	}
	return best
}

// deadlineStatus classifies a conference by its nearest deadline.
func deadlineStatus(soonest, today string) string {
	if soonest == "" {
		return ""
	}
	if soonest >= today {
		return "upcoming"
	}
	return "past"
}

// monthRange parses a YYYY-MM query into [start, end) date strings.
func monthRange(month string) (start, end string, err error) {
	if len(month) != 7 || month[4] != '-' {
		return "", "", errBadRequest
	}
	var year, mon int
	if _, e := fmt.Sscanf(month, "%d-%d", &year, &mon); e != nil {
		return "", "", errBadRequest
	}
	if year < 1900 || year > 9999 || mon < 1 || mon > 12 {
		return "", "", errBadRequest
	}
	start = pad(year) + "-" + pad(mon) + "-01"
	em := mon
	if em == 12 {
		end = pad(year+1) + "-01-01"
	} else {
		end = pad(year) + "-" + pad(em+1) + "-01"
	}
	return start, end, nil
}

// pad zero-fills a month/year to two digits.
func pad(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
