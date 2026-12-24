// Precheck: reject candidates before spending a fetch or an LLM call.
package pipeline

import (
	"confnotifier/internal/conf"
)

// reject tallies a precheck rejection by reason instead of logging one line
// per junk URL: a large run filters thousands of candidates and those lines
// drowned the actionable output.
func (cp *CandidateProcessor) reject(reason string) {
	if cp.filtered == nil {
		cp.filtered = map[string]int{}
	}
	cp.filtered[reason]++
}

// FilteredCounts reports precheck rejections by reason (for the run summary).
func (cp *CandidateProcessor) FilteredCounts() map[string]int { return cp.filtered }

// precheck rejects a candidate before any fetch or LLM call is spent:
// already-decided, already-saved, or junk. It returns the outcome and true
// when the candidate must be skipped.
//
// Rejecting on signal rather than one log line per junk URL matters: a large
// run filters thousands of candidates and those lines drowned the output.
func (cp *CandidateProcessor) precheck(url string) (Outcome, bool) {
	if cp.terminal[url] {
		cp.reject("already_decided")
		return AlreadyDecided, true
	}
	if cp.index.FindByUrl(url) != 0 {
		cp.logger.Printf("Duplicate (URL already saved), skipping: %s", url)
		return DuplicateURL, true
	}
	// Infrastructure hosts, non-HTML URLs, past editions and bare hostnames
	// with no conference signal are rejected here. A URL with a path but no
	// hostname signal is still worth extracting.
	if reason := conf.FilterReason(url, cp.now()); reason != "" {
		cp.reject(reason)
		if conf.IsStaleReason(reason) {
			return StaleURL, true
		}
		return NotConference, true
	}
	return Outcome(0), false
}
