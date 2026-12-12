package extract

import (
	"context"
	"time"

	"confnotifier/internal/limiter"
)

// acquire reserves one request and `n` tokens on a key that can serve them
// now. It blocks (ctx-aware) only when every live key is momentarily full,
// then retries; daily-exhausted keys are skipped without blocking.
func (p *keyPool) acquire(ctx context.Context, n int) (*keySlot, int, error) {
	if p.tpm > 0 && n > p.tpm {
		n = p.tpm // a single oversized request must still be schedulable
	}
	for {
		start := int(p.idx.Load())
		live := 0
		wait := time.Duration(-1)
		for i := 0; i < len(p.slots); i++ {
			pos := (start + i) % len(p.slots)
			s := p.slots[pos]
			if s.dead.Load() {
				continue
			}
			live++
			if s.lim.DailyExhausted() {
				continue
			}
			if d, ok := s.lim.TryAcquire(); !ok {
				wait = shorter(wait, d)
				continue
			}
			if d, ok := s.tokens.reserve(n); !ok {
				s.lim.Release() // request not sent: give the slot back
				wait = shorter(wait, d)
				continue
			}
			p.idx.Store(int32(pos + 1))
			return s, pos, nil
		}
		if live == 0 {
			return nil, -1, errAllKeysRejected
		}
		if wait < 0 {
			return nil, -1, limiter.ErrDailyExhausted
		}
		if wait < time.Second {
			wait = time.Second
		}
		if wait > 30*time.Second {
			wait = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return nil, -1, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// shorter returns the smaller non-negative duration.
func shorter(a, b time.Duration) time.Duration {
	if a < 0 || (b >= 0 && b < a) {
		return b
	}
	return a
}
