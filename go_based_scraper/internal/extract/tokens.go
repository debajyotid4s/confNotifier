package extract

import (
	"sync"
	"time"
)

// tokenWindow tracks tokens reserved against a per-minute limit (TPM). It is
// the piece the request-per-minute limiter cannot see: one large page consumes
// as much budget as several small ones.
type tokenWindow struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   []tokenHit
	now    func() time.Time
}

type tokenHit struct {
	at time.Time
	n  int
}

func newTokenWindow(limit int) *tokenWindow {
	return &tokenWindow{limit: limit, window: time.Minute, now: time.Now}
}

// reserve claims n tokens if they fit now, so two concurrent requests cannot
// both slip past the same remaining budget. When they do not fit, the duration
// is how long until enough of the oldest reservations expire to make room.
func (w *tokenWindow) reserve(n int) (time.Duration, bool) {
	if w.limit <= 0 {
		return 0, true
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.evict()
	used := 0
	for _, h := range w.hits {
		used += h.n
	}
	if used+n <= w.limit {
		w.hits = append(w.hits, tokenHit{at: w.now(), n: n})
		return 0, true
	}
	need := used + n - w.limit
	freed := 0
	for _, h := range w.hits {
		freed += h.n
		if freed >= need {
			return h.at.Add(w.window).Sub(w.now()), false
		}
	}
	return w.window, false
}

func (w *tokenWindow) evict() {
	cutoff := w.now().Add(-w.window)
	i := 0
	for i < len(w.hits) && !w.hits[i].at.After(cutoff) {
		i++
	}
	if i > 0 {
		w.hits = append(w.hits[:0], w.hits[i:]...)
	}
}

// estimateTokens approximates the tokens one request will bill: the prompt at
// roughly four characters per token plus the structured reply headroom. The
// provider counts both, and an under-estimate is what causes 429 storms.
func estimateTokens(system, user string, maxOut int) int {
	out := maxOut
	if out > 800 {
		out = 800
	}
	return (len(system)+len(user))/4 + out + 8
}
