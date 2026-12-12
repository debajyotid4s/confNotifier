package extract

import (
	"context"
	"testing"
)

func TestPoolSpreadsAcrossHealthyKeys(t *testing.T) {
	p := newKeyPool([]string{"a", "b"}, 30, 1000, 0)
	ctx := context.Background()
	s1, _, err1 := p.acquire(ctx, 10)
	s2, _, err2 := p.acquire(ctx, 10)
	if err1 != nil || err2 != nil {
		t.Fatalf("acquire: %v %v", err1, err2)
	}
	if s1.key == s2.key {
		t.Fatalf("both requests used key %q; expected round-robin", s1.key)
	}
}

func TestPoolSkipsExhaustedKey(t *testing.T) {
	p := newKeyPool([]string{"a", "b"}, 10, 1, 0) // one request per day per key
	ctx := context.Background()
	s1, _, _ := p.acquire(ctx, 10)
	if s1.key != "a" {
		t.Fatalf("first key = %q, want a", s1.key)
	}
	s2, _, err := p.acquire(ctx, 10)
	if err != nil || s2.key != "b" {
		t.Fatalf("second = %q, %v; want key b", s2.key, err)
	}
	if !p.allExhausted() {
		t.Fatal("expected all keys exhausted after both daily caps")
	}
}

func TestPoolAllKeysDead(t *testing.T) {
	p := newKeyPool([]string{"a"}, 30, 1000, 0)
	p.retire(0)
	if _, _, err := p.acquire(context.Background(), 10); err != errAllKeysRejected {
		t.Fatalf("err = %v, want errAllKeysRejected", err)
	}
}

func TestTokenWindowPaces(t *testing.T) {
	w := newTokenWindow(100)
	if d, ok := w.reserve(60); !ok || d != 0 {
		t.Fatalf("first reserve = %s,%v", d, ok)
	}
	if _, ok := w.reserve(60); ok {
		t.Fatal("second 60-token reservation must not fit")
	}
	if _, ok := w.reserve(40); !ok {
		t.Fatal("40 tokens should still fit")
	}
	if d, ok := w.reserve(150); ok || d <= 0 {
		t.Fatalf("oversized reserve = %s,%v", d, ok)
	}
}

func TestEstimateTokens(t *testing.T) {
	if got := estimateTokens("sys", "12345678", 2000); got != 810 {
		t.Fatalf("estimateTokens = %d, want 809", got)
	}
	if got := estimateTokens("", "", 100); got != 108 {
		t.Fatalf("estimateTokens small max = %d, want 108", got)
	}
}
