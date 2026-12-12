package extract

import "testing"

func TestKeyRingRetiresRejectedKeys(t *testing.T) {
	r := newKeyRing([]string{"bad", "good"})
	key, pos, ok := r.current()
	if !ok || key != "bad" || pos != 0 {
		t.Fatalf("current = %q,%d,%v", key, pos, ok)
	}
	r.retire(pos)
	key, pos, ok = r.current()
	if !ok || key != "good" || pos != 1 {
		t.Fatalf("after retire current = %q,%d,%v", key, pos, ok)
	}
	r.retire(pos)
	if _, _, ok := r.current(); ok {
		t.Fatal("expected no live key once all are retired")
	}
}

func TestKeyRingWrapsToLiveKey(t *testing.T) {
	r := newKeyRing([]string{"a", "b", "c"})
	r.retire(0)
	r.idx.Store(2)
	key, pos, ok := r.current()
	if !ok || key != "c" || pos != 2 {
		t.Fatalf("current = %q,%d,%v", key, pos, ok)
	}
	r.idx.Store(3) // wraps to index 0, which is dead -> must land on 1
	key, pos, ok = r.current()
	if !ok || key != "b" || pos != 1 {
		t.Fatalf("wrapped current = %q,%d,%v", key, pos, ok)
	}
}
