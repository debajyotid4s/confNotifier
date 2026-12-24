package discovery

import "time"

// cadenceStep is the edition interval in years for a cadenced source.
func cadenceStep(s Source) int {
	switch s.Cadence {
	case "biennial":
		return 2
	case "triennial":
		return 3
	default:
		return 1
	}
}

// currentYear is the edition year considered "now" (injectable for tests).
func currentYear(now time.Time) int {
	return now.Year()
}

// likelyCfpPrefixes are department/faculty hostnames that commonly host a
// conference or CFP on a university domain.
var likelyCfpPrefixes = []string{
	"cse", "eee", "me", "ce", "iee", "bba", "ee", "pme",
	"uob", "business", "engineering", "mba", "ibm", "rfd",
}

// isBigUniversity reports whether a domain is one the scraper prioritises for
// proactive subdomain seeding.
func isBigUniversity(domain string) bool {
	switch domain {
	case "kuet.ac.bd", "mist.ac.bd", "buet.ac.bd", "bracu.ac.bd", "sust.edu":
		return true
	}
	return false
}

// seedSubdomainPrefixes adds any unseeded likely-CFP hostnames to a
// subdomain_probe source for a prioritised university, so future editions on
// those subdomains are probed even before link-discovery has seen them.
func seedSubdomainPrefixes(s *Source) {
	domain := trimRight(trimRight(s.BaseDomain, "."), ".")
	if !isBigUniversity(domain) {
		return
	}
	existing := map[string]bool{}
	for _, p := range s.KnownPrefixes {
		existing[trimAll(p)] = true
	}
	for _, p := range likelyCfpPrefixes {
		if !existing[p] {
			s.KnownPrefixes = append(s.KnownPrefixes, p)
		}
	}
}

// probeYears returns the years to probe for a source, newest first.
// For cadenced sources the anchor is whichever is newer — the file's static
// last_known_year or a year the code has since confirmed — and the window
// extends exactly one cycle past the current year, so it stays small forever.
// For probe_years sources, stale entries are voided with a current-window
// fallback.
func probeYears(s Source, lastConfirmed *int, now time.Time) []int {
	year := currentYear(now)
	if s.Cadence != "" && s.LastKnownYear != nil {
		interval := cadenceStep(s)
		anchor := *s.LastKnownYear
		if lastConfirmed != nil && *lastConfirmed > anchor {
			anchor = *lastConfirmed
		}
		var years []int
		for y := anchor; y <= year+interval; y += interval {
			years = append(years, y)
		}
		return reverse(years)
	}
	live := []int{}
	for _, y := range s.ProbeYears {
		if y >= year {
			live = append(live, y)
		}
	}
	if len(live) > 0 {
		return reverse(live)
	}
	// Stale configured years: fall back to a small current window.
	width := 2
	if len(s.ProbeYears) < 3 {
		width = 1
	}
	out := []int{}
	for i := width; i >= 0; i-- {
		out = append(out, year+i)
	}
	return out
}

// orderCandidates puts the learned working_candidate first, keeping the rest in
// declared order. Once a pattern wins once, every future run tries it first.
func orderCandidates(candidates []string, workingCandidate string) []string {
	if workingCandidate == "" {
		return candidates
	}
	out := []string{}
	if contains(candidates, workingCandidate) {
		out = append(out, workingCandidate)
	}
	for _, c := range candidates {
		if c != workingCandidate {
			out = append(out, c)
		}
	}
	return out
}
