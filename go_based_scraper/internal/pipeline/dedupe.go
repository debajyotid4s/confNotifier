// In-run candidate dedupe.
package pipeline

import (
	"log"

	"confnotifier/internal/discovery"
)

// dedupeCandidates removes canonical duplicates before the extraction loop.
// Discovery and the pending table are normally already unique, but this
// guarantees the loop never pays a fetch + LLM call twice for the same page —
// duplicate work was visible in production runs (the same URL extracted
// several times).
func dedupeCandidates(in []string, logger *log.Logger) []string {
	if len(in) < 2 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, u := range in {
		key := discovery.CanonicalURL(u)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, u)
	}
	if dropped := len(in) - len(out); dropped > 0 && logger != nil {
		logger.Printf("dedupe: dropped %d duplicate candidate(s) in-run", dropped)
	}
	return out
}
