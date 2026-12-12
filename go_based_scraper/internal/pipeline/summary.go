// Run-summary formatting helpers.
package pipeline

import (
	"fmt"
	"sort"
	"strings"
)

// summaryReasonOrder keeps the precheck summary stable and readable: the big
// classes first, then anything else alphabetically.
var summaryReasonOrder = []string{
	"already_decided", "no_signal", "blocked_host", "junk_segment",
	"stale_year", "stale_wording", "non_html",
}

// formatReasonCounts renders a reason tally as "already_decided=431
// no_signal=2140" without one log line per URL.
func formatReasonCounts(counts map[string]int) string {
	parts := make([]string, 0, len(counts))
	seen := map[string]bool{}
	for _, reason := range summaryReasonOrder {
		if n := counts[reason]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", reason, n))
			seen[reason] = true
		}
	}
	rest := make([]string, 0, len(counts))
	for reason := range counts {
		if !seen[reason] {
			rest = append(rest, reason)
		}
	}
	sort.Strings(rest)
	for _, reason := range rest {
		parts = append(parts, fmt.Sprintf("%s=%d", reason, counts[reason]))
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, " ")
}
