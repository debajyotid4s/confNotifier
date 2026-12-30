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

// LoadUndatedRows returns saved conferences that have not announced any deadline
// and were last opened over a week ago, longest wait first. They are the one
// exception to "a visited link is never opened again": without it their deadline
// would never be seen. It ends when a deadline is found or the conference starts.
func LoadUndatedRows(ctx context.Context, p *Pool, limit int) ([]VerificationRow, error) {
	return verificationRows(ctx, p, `
		WHERE abstract_deadline IS NULL AND full_paper_deadline IS NULL
		  AND (date_start IS NULL OR date_start > CURRENT_DATE)
		  AND COALESCE(deadline_last_verified, created_at) <= NOW() - INTERVAL '7 days'
		ORDER BY COALESCE(deadline_last_verified, created_at)
		LIMIT `+strconv.Itoa(limit))
}

// MarkDeadlineChecked records that a conference without a deadline was opened, and
// fills in its dates when the page now gives them. Stored dates are never replaced.
func MarkDeadlineChecked(ctx context.Context, p *Pool, id int, start, end any) error {
	if _, err := p.Exec(ctx, "UPDATE conferences SET deadline_last_verified = NOW() WHERE id = $1", id); err != nil {
		return fmt.Errorf("mark conference %d checked: %w", id, err)
	}
	if start == nil {
		return nil
	}
	_, err := p.Exec(ctx, "UPDATE conferences c SET date_start = $2::date, date_end = COALESCE(c.date_end, $3::date), "+
		"updated_at = NOW() WHERE c.id = $1 AND c.date_start IS NULL AND NOT EXISTS (SELECT 1 FROM conferences o "+
		"WHERE o.id <> c.id AND o.website = c.website AND o.date_start = $2::date)", id, start, end)
	if err != nil {
		return fmt.Errorf("fill dates of conference %d: %w", id, err)
	}
	return nil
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
