package store

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// VerificationRow is one conference awaiting deadline re-verification.
type VerificationRow struct {
	ID           int
	Title        string
	Website      string
	RawSource    string
	DateStart    *string
	AbstractDL   *string
	AbstractLbl  *string
	FullPAPERDL  *string
	FullPAPERLbl *string
}

// LoadVerificationRows returns conferences with a submission deadline inside the
// verify window, ordered by start date: every one the daily digest shows, whatever
// its start date, and those whose deadline just passed until they start. Mirrors
// scraper/verifier/queries._load_conferences_for_verification.
func LoadVerificationRows(ctx context.Context, p *Pool, windowDays int) ([]VerificationRow, error) {
	return verificationRows(ctx, p, `
		WHERE (date_start IS NULL OR date_start > CURRENT_DATE
		       OR abstract_deadline >= CURRENT_DATE OR full_paper_deadline >= CURRENT_DATE)
		  AND (
		        (abstract_deadline IS NOT NULL
		         AND abstract_deadline >= CURRENT_DATE - INTERVAL '`+strconv.Itoa(windowDays)+` days'
		         AND abstract_deadline <= CURRENT_DATE + INTERVAL '`+strconv.Itoa(windowDays)+` days')
		        OR
		        (full_paper_deadline IS NOT NULL
		         AND full_paper_deadline >= CURRENT_DATE - INTERVAL '`+strconv.Itoa(windowDays)+` days'
		         AND full_paper_deadline <= CURRENT_DATE + INTERVAL '`+strconv.Itoa(windowDays)+` days')
		      )
		ORDER BY date_start ASC`)
}

// LoadWeeklyRows returns saved conferences that no other check would open again
// and that were last opened over a week ago, longest wait first:
//   - no open deadline and not started yet: the deadline may still be announced
//     (QPAIN 2027 was saved before its deadline and never announced), or the
//     conference postponed with a new one long after the old one passed;
//   - an open deadline after the conference itself, which cannot be right: the
//     conference was postponed (AICBM 2026 became ICEDBR 2027).
//
// Without a conference date nothing says when to stop, so one whose deadline
// passed over a year ago is left alone.
func LoadWeeklyRows(ctx context.Context, p *Pool, limit int) ([]VerificationRow, error) {
	return verificationRows(ctx, p, `
		WHERE ((COALESCE(GREATEST(abstract_deadline, full_paper_deadline) < CURRENT_DATE, TRUE)
		        AND (date_start > CURRENT_DATE OR (date_start IS NULL AND
		             COALESCE(GREATEST(abstract_deadline, full_paper_deadline) > CURRENT_DATE - 365, TRUE))))
		    OR (GREATEST(abstract_deadline, full_paper_deadline) >= CURRENT_DATE
		        AND GREATEST(abstract_deadline, full_paper_deadline) > COALESCE(date_end, date_start)))
		  AND COALESCE(deadline_last_verified, created_at) <= NOW() - INTERVAL '7 days'
		ORDER BY COALESCE(deadline_last_verified, created_at)
		LIMIT `+strconv.Itoa(limit))
}

// MarkDeadlineChecked records when a conference's page was last opened.
func MarkDeadlineChecked(ctx context.Context, p *Pool, id int) error {
	if _, err := p.Exec(ctx, "UPDATE conferences SET deadline_last_verified = NOW() WHERE id = $1", id); err != nil {
		return fmt.Errorf("mark conference %d checked: %w", id, err)
	}
	return nil
}

// UpdateConferenceDates stores the dates its page now gives, and the title too
// when the conference moved, since a postponed one is often renamed. It reports
// whether anything changed. The row is left alone when another one already has
// that website and date.
func UpdateConferenceDates(ctx context.Context, p *Pool, id int, title string, start, end any) (bool, error) {
	tag, err := p.Exec(ctx, "UPDATE conferences c SET "+
		"title = CASE WHEN c.date_start <> $2::date THEN COALESCE(NULLIF($4, ''), c.title) ELSE c.title END, "+
		"date_end = CASE WHEN c.date_start <> $2::date THEN $3::date ELSE COALESCE($3::date, c.date_end) END, "+
		"date_start = $2::date, updated_at = NOW() "+
		"WHERE c.id = $1 AND (c.date_start IS DISTINCT FROM $2::date "+
		"OR ($3::date IS NOT NULL AND c.date_end IS DISTINCT FROM $3::date)) "+
		"AND NOT EXISTS (SELECT 1 FROM conferences o WHERE o.id <> c.id AND o.website = c.website "+
		"AND o.date_start = $2::date)", id, start, end, title)
	if err != nil {
		return false, fmt.Errorf("update dates of conference %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

// verificationRows loads the conferences selected by a WHERE clause.
func verificationRows(ctx context.Context, p *Pool, where string) ([]VerificationRow, error) {
	rows, err := p.Query(ctx, `
		SELECT id, COALESCE(title, ''), COALESCE(website, ''), COALESCE(raw_source, ''), date_start,
		       abstract_deadline, abstract_deadline_label,
		       full_paper_deadline, full_paper_deadline_label
		FROM conferences`+where)
	if err != nil {
		return nil, fmt.Errorf("load verification rows: %w", err)
	}
	defer rows.Close()
	var out []VerificationRow
	for rows.Next() {
		var r VerificationRow
		var ds, ab, al, fp, fl any
		if err := rows.Scan(&r.ID, &r.Title, &r.Website, &r.RawSource, &ds, &ab, &al, &fp, &fl); err != nil {
			return nil, fmt.Errorf("scan verification row: %w", err)
		}
		r.DateStart = dateStr(ds)
		r.AbstractDL = dateStr(ab)
		r.AbstractLbl = dateStr(al)
		r.FullPAPERDL = dateStr(fp)
		r.FullPAPERLbl = dateStr(fl)
		out = append(out, r)
	}
	return out, rows.Err()
}

// dateStr renders a DB date (string / []byte / time.Time) as an ISO string, or
// nil when the value is NULL.
func dateStr(v any) *string {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		return &t
	case []byte:
		s := string(t)
		return &s
	case time.Time:
		s := t.Format("2006-01-02")
		return &s
	default:
		s := fmt.Sprintf("%v", t)
		return &s
	}
}
