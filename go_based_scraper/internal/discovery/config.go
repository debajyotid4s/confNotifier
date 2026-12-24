package discovery

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Source is one entry from config/sources.json. The type identity decides how
// its live URL(s) are built (see buildURLs). Mirrors scraper/sources/config.py
// + scraper/sources/urls.py.
type Source struct {
	Type          string   `json:"type"`
	Name          string   `json:"name"`
	BaseURL       string   `json:"base_url"`
	BaseDomain    string   `json:"base_domain"`
	Candidates    []string `json:"candidates"`
	ProbeYears    []int    `json:"probe_years"`
	KnownPrefixes []string `json:"known_prefixes"`
	Cadence       string   `json:"cadence"`
	LastKnownYear *int     `json:"last_known_year"`
	VerifyYear    bool     `json:"verify_year_in_content"`
	DiscoverLinks bool     `json:"discover_links"`
}

// LoadSources reads the unified discovery config: config/sources.json holds
// every entry ("regular" homepages plus "path_probe" / "subdomain_probe"
// specials). The legacy config/specials.json is NOT read — Python retired it
// (scraper/sources/config.py: "no longer read anywhere") and its entries were
// merged into sources.json; reading both would double-load the specials and
// resurrect the dropped conf_info_bd aggregator.
//
// The config directory is resolved relative to the current working directory,
// searching upward through parent directories so the scraper works whether it
// is launched from the repo root or from go_based_scraper/. A missing or
// malformed file degrades to "no sources" rather than aborting.
func LoadSources(path string) []Source {
	cfgDir := configDir()
	return readSourcesFile(filepath.Join(cfgDir, "config", "sources.json"))
}

// configDir locates the config/ directory holding sources.json and
// specials.json, searching the current working directory and its parents so the
// scraper runs from either the repo root or go_based_scraper/.
func configDir() string {
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "config", "sources.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}

// readSourcesFile parses one config file into Source entries, returning nil on
// any error (missing file, bad JSON, wrong shape).
func readSourcesFile(path string) []Source {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var sources []Source
	if err := json.Unmarshal(data, &sources); err != nil {
		return nil
	}
	return sources
}

// RegularDomains returns the base_url of every "regular" source, in order.
func RegularDomains(sources []Source) []string {
	var out []string
	for _, s := range sources {
		if s.Type == "regular" && s.BaseURL != "" {
			out = append(out, s.BaseURL)
		}
	}
	return out
}
