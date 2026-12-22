// domain_stats: homepage link-count history (deterministic change detection).
package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// DomainStat is one domain's recorded homepage link-count state.
type DomainStat struct {
	Domain          string
	LinksFound      int
	History         []int
	Baseline        int
	ConsecutiveZero int
}

// LoadDomainStats fetches the stored state for the given domains.
func LoadDomainStats(ctx context.Context, p *Pool, domains []string) (map[string]DomainStat, error) {
	if len(domains) == 0 {
		return map[string]DomainStat{}, nil
	}
	rows, err := p.Query(ctx,
		"SELECT domain, history, baseline_links, consecutive_zero "+
			"FROM domain_stats WHERE domain = ANY($1)", domains)
	if err != nil {
		return nil, fmt.Errorf("load domain stats: %w", err)
	}
	defer rows.Close()
	out := make(map[string]DomainStat, len(domains))
	for rows.Next() {
		var (
			st      DomainStat
			history *string
			zeros   *int
		)
		if err := rows.Scan(&st.Domain, &history, &st.Baseline, &zeros); err != nil {
			return nil, fmt.Errorf("scan domain stat: %w", err)
		}
		if history != nil {
			_ = json.Unmarshal([]byte(*history), &st.History)
		}
		if zeros != nil {
			st.ConsecutiveZero = *zeros
		}
		out[st.Domain] = st
	}
	return out, rows.Err()
}

// SaveDomainStats writes one run's counts for every domain in a single trip.
func SaveDomainStats(ctx context.Context, p *Pool, stats []DomainStat) error {
	if len(stats) == 0 {
		return nil
	}
	placeholders := ""
	args := make([]any, 0, len(stats)*5)
	for i, st := range stats {
		if i > 0 {
			placeholders += ", "
		}
		placeholders += fmt.Sprintf("($%d, $%d, $%d, $%d, $%d)",
			i*5+1, i*5+2, i*5+3, i*5+4, i*5+5)
		history, err := json.Marshal(st.History)
		if err != nil {
			return fmt.Errorf("encode history for %s: %w", st.Domain, err)
		}
		args = append(args, st.Domain, st.LinksFound, string(history), st.Baseline, st.ConsecutiveZero)
	}
	_, err := p.Exec(ctx,
		"INSERT INTO domain_stats (domain, links_found, history, baseline_links, consecutive_zero) "+
			"VALUES "+placeholders+" ON CONFLICT (domain) DO UPDATE SET "+
			"links_found = EXCLUDED.links_found, history = EXCLUDED.history, "+
			"baseline_links = EXCLUDED.baseline_links, consecutive_zero = EXCLUDED.consecutive_zero",
		args...)
	if err != nil {
		return fmt.Errorf("upsert domain stats: %w", err)
	}
	return nil
}
