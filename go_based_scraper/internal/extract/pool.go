package extract

import (
	"errors"
	"sync/atomic"
	"time"

	"confnotifier/internal/limiter"
)

// errAllKeysRejected is returned once every configured key failed auth.
var errAllKeysRejected = errors.New("complete: every API key was rejected (401/403)")

// keySlot is one API key and its own quota. Providers meter per key, so a
// shared limiter would serialise every key down to one key's budget.
type keySlot struct {
	key    string
	lim    *limiter.Limiter
	tokens *tokenWindow
	dead   atomic.Bool
}

// keyPool hands out whichever live key can serve a request now, spreading load
// round-robin and retiring keys the provider rejects with 401/403.
type keyPool struct {
	slots []*keySlot
	idx   atomic.Int32
	tpm   int
}

func newKeyPool(keys []string, rpm, rpd, tpm int) *keyPool {
	p := &keyPool{tpm: tpm}
	for _, k := range keys {
		p.slots = append(p.slots, &keySlot{
			key:    k,
			lim:    limiter.New(rpm, rpd, time.Minute),
			tokens: newTokenWindow(tpm),
		})
	}
	return p
}

func (p *keyPool) len() int { return len(p.slots) }

// retire marks a key permanently dead and moves the cursor past it.
func (p *keyPool) retire(pos int) {
	if pos >= 0 && pos < len(p.slots) {
		p.slots[pos].dead.Store(true)
	}
	p.idx.Store(int32(pos + 1))
}

func (p *keyPool) dailyCount() int {
	n := 0
	for _, s := range p.slots {
		n += s.lim.DailyCount()
	}
	return n
}

// allExhausted reports that no live key has daily budget left.
func (p *keyPool) allExhausted() bool {
	for _, s := range p.slots {
		if !s.dead.Load() && !s.lim.DailyExhausted() {
			return false
		}
	}
	return true
}
