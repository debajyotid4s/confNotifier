package api

import (
	"errors"
	"time"
)

// conferenceJSON maps one row to the response contract. A column without a value
// becomes JSON null (via optStr), never "".
func conferenceJSON(c conferenceRow, today string) map[string]any {
	return map[string]any{
		"id":                           c.id,
		"name":                         c.title,
		"start_date":                   optStr(c.dateStart),
		"end_date":                     optStr(c.dateEnd),
		"status":                       optStr(deadlineStatus(c, today)),
		"next_deadline":                nextDeadline(c, today),
		"website":                      optStr(c.website),
		"location":                     optStr(c.city),
		"organizer":                    optStr(c.organizer),
		"category":                     optStr(c.category),
		"abstract_deadline":            optStr(c.abstractDeadline),
		"full_paper_deadline":          optStr(c.fullPaperDeadline),
		"abstract_deadline_previous":   optStr(c.abstractPrevious),
		"full_paper_deadline_previous": optStr(c.fullPaperPrevious),
		"description":                  optStr(c.description),
	}
}

// conferenceListJSON maps rows for a list. bookmarked is the same for the whole
// list: true for the caller's bookmarks, nil (null) for the public lists.
func conferenceListJSON(rows []conferenceRow, bookmarked any) []map[string]any {
	today := nowDate()
	out := make([]map[string]any, 0, len(rows))
	for _, c := range rows {
		m := conferenceJSON(c, today)
		m["bookmarked"] = bookmarked
		out = append(out, m)
	}
	return out
}

// nextDeadline is the submission a paper can still make, soonest first: once the
// abstract deadline has passed it is the full paper's. It is nil (null) when none
// is open.
func nextDeadline(c conferenceRow, today string) any {
	next := map[string]any{"type": "abstract", "label": "Abstract submission", "date": c.abstractDeadline}
	abstractOpen, fullOpen := c.abstractDeadline >= today, c.fullPaperDeadline >= today
	if !abstractOpen && !fullOpen {
		return nil
	}
	if fullOpen && (!abstractOpen || c.fullPaperDeadline < c.abstractDeadline) {
		next = map[string]any{"type": "full_paper", "label": "Full paper submission", "date": c.fullPaperDeadline}
	}
	return next
}

// deadlineStatus is "upcoming" while any submission is open, "past" once the last
// one has closed, and "" when no deadline is known.
func deadlineStatus(c conferenceRow, today string) string {
	last := max(c.abstractDeadline, c.fullPaperDeadline)
	switch {
	case last == "":
		return ""
	case last >= today:
		return "upcoming"
	}
	return "past"
}

// monthRange parses a YYYY-MM query into [start, end) date strings.
func monthRange(month string) (start, end string, err error) {
	first, err := time.Parse("2006-01", month)
	if err != nil {
		return "", "", err
	}
	if first.Year() < 1900 {
		return "", "", errors.New("year out of range")
	}
	return first.Format(time.DateOnly), first.AddDate(0, 1, 0).Format(time.DateOnly), nil
}
