package extract

import (
	"errors"
	"sync/atomic"
)

// errAllKeysRejected is returned once every configured key failed auth.
var errAllKeysRejected = errors.New("complete: every API key was rejected (401/403)")

// keyRing rotates API keys and permanently retires keys the endpoint rejects
// with 401/403. Retired keys are never tried again in this process, so a dead
// key costs one request, not one per candidate.
type keyRing struct {
	keys []string
	idx  atomic.Int32
	dead []atomic.Bool
}

func newKeyRing(keys []string) *keyRing {
	return &keyRing{keys: keys, dead: make([]atomic.Bool, len(keys))}
}

func (k *keyRing) len() int { return len(k.keys) }

// current returns the first live key at or after the rotating index. It moves
// the index forward so the next call after a retire picks the next key.
func (k *keyRing) current() (string, int, bool) {
	n := len(k.keys)
	start := int(k.idx.Load())
	for i := 0; i < n; i++ {
		pos := (start + i) % n
		if !k.dead[pos].Load() {
			k.idx.Store(int32(pos))
			return k.keys[pos], pos, true
		}
	}
	return "", -1, false
}

// retire marks keys[pos] dead and advances past it.
func (k *keyRing) retire(pos int) {
	if pos >= 0 && pos < len(k.dead) {
		k.dead[pos].Store(true)
	}
	k.idx.Store(int32(pos + 1))
}
