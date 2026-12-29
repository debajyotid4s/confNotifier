package store

import (
	"context"
	"fmt"
)

// LoadVisitedYears returns every URL already decided, conference or not, with
// the latest edition year that visit covers: the year it was first seen, or the
// year of the conference saved from it when that is later (QPAIN 2026 was
// already announced in 2025).
func LoadVisitedYears(ctx context.Context, p *Pool) (map[string]int, error) {
	rows, err := p.Query(ctx, "SELECT url, MAX(year)::int FROM ("+
		"SELECT url, EXTRACT(YEAR FROM first_seen AT TIME ZONE 'UTC') AS year "+
		"FROM seen_links WHERE status IN "+sqlTerms(TerminalStatuses)+
		" UNION ALL "+
		"SELECT website, EXTRACT(YEAR FROM date_start) FROM conferences "+
		"WHERE website <> '' AND date_start IS NOT NULL"+
		") visits GROUP BY url")
	if err != nil {
		return nil, fmt.Errorf("load visited years: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var url string
		var year int
		if err := rows.Scan(&url, &year); err != nil {
			return nil, fmt.Errorf("scan visited year: %w", err)
		}
		out[url] = year
	}
	return out, rows.Err()
}
