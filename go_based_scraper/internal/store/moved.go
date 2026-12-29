package store

import (
	"context"
	"fmt"
)

// LoadURLsByHostName returns the seen links whose host starts with this label
// (icfmucc finds https://icfmucc.iiuc.ac.bd/), newest first.
func LoadURLsByHostName(ctx context.Context, p *Pool, name string) ([]string, error) {
	rows, err := p.Query(ctx, "SELECT url FROM seen_links "+
		`WHERE split_part(regexp_replace(lower(url), '^https?://(www\.)?', ''), '.', 1) = $1 `+
		"ORDER BY last_seen DESC LIMIT 3", name)
	if err != nil {
		return nil, fmt.Errorf("load links named %s: %w", name, err)
	}
	defer rows.Close()
	var urls []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, fmt.Errorf("scan link named %s: %w", name, err)
		}
		urls = append(urls, u)
	}
	return urls, rows.Err()
}

// MoveConferenceWebsite records a conference's new address. It leaves the row
// alone when another row already has that address and date.
func MoveConferenceWebsite(ctx context.Context, p *Pool, id int, website string) error {
	_, err := p.Exec(ctx, "UPDATE conferences c SET website = $1, updated_at = NOW() WHERE id = $2 "+
		"AND NOT EXISTS (SELECT 1 FROM conferences o WHERE o.id <> c.id AND o.website = $1 "+
		"AND o.date_start IS NOT DISTINCT FROM c.date_start)", website, id)
	if err != nil {
		return fmt.Errorf("move conference %d: %w", id, err)
	}
	return nil
}
