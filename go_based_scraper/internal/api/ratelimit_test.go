package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestRateLimiter: a full burst, then a steady refill, and never more.
func TestRateLimiter(t *testing.T) {
	rl := newRateLimiter(policy{name: "read", limit: 60, window: time.Minute})
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	rl.now = func() time.Time { return now }
	passed := func(n int) (ok int) {
		for range n {
			if rl.take("a").allowed {
				ok++
			}
		}
		return ok
	}
	if got := passed(100); got != 60 {
		t.Errorf("burst: %d passed, want 60", got)
	}
	if q := rl.take("a"); q.allowed || q.wait != time.Second {
		t.Errorf("over the quota: %+v, want a one second wait", q)
	}
	now = now.Add(time.Second)
	if got := passed(5); got != 1 {
		t.Errorf("a second later: %d passed, want 1", got)
	}
	// A fixed window would allow a second burst right here.
	now = now.Add(29 * time.Second)
	if got := passed(100); got != 29 {
		t.Errorf("half a minute later: %d passed, want 29", got)
	}
	now = now.Add(time.Hour)
	if got := passed(100); got != 60 {
		t.Errorf("after an hour: %d passed, want 60", got)
	}
	if !rl.take("b").allowed {
		t.Error("another client has its own quota")
	}
	now = now.Add(time.Hour)
	rl.take("c")
	if len(rl.buckets) != 1 {
		t.Errorf("%d buckets kept, want only the active client", len(rl.buckets))
	}
}

func TestRateLimiterIsExactUnderConcurrency(t *testing.T) {
	rl := newRateLimiter(policy{name: "read", limit: 50, window: time.Hour})
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 500 {
		wg.Go(func() {
			if rl.take("a").allowed {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 50 {
		t.Errorf("%d passed, want exactly 50", ok.Load())
	}
}

// TestRateLimiterMemoryIsBounded: a flood of addresses cannot fill the memory, and
// known clients keep their own quota.
func TestRateLimiterMemoryIsBounded(t *testing.T) {
	rl := newRateLimiter(policy{name: "read", limit: 5, window: time.Hour})
	rl.take("known")
	for i := range maxBuckets + 1000 {
		rl.take(fmt.Sprint(i))
	}
	if len(rl.buckets) > maxBuckets+1 {
		t.Errorf("%d buckets, want at most %d", len(rl.buckets), maxBuckets+1)
	}
	if !rl.take("known").allowed {
		t.Error("a known client lost its quota")
	}
}

// TestLimitedRoutes drives the real handler: which requests share a quota, and what
// the client is told.
func TestLimitedRoutes(t *testing.T) {
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("PUBLIC_RATE_LIMIT", "2")
	t.Setenv("NOTIFY_SECRET", "s3cr3t")
	s := NewServer(nil)
	h := s.Handler()
	hit := func(method, path, ip, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("CF-Connecting-IP", ip)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr
	}
	// A bad month is a 400 without a database.
	const read = "/conferences/calendar"
	first := hit("GET", read, "1.1.1.1", "")
	if first.Code != 400 || first.Header().Get("RateLimit-Policy") != `"read";q=2;w=60` ||
		first.Header().Get("RateLimit") != `"read";a=1;w=30` || first.Header().Get("Retry-After") != "" {
		t.Errorf("first read = %d %v", first.Code, first.Header())
	}
	hit("GET", "/api/v1"+read, "1.1.1.1", "") // the same quota
	over := hit("GET", read, "1.1.1.1", "")
	if over.Code != 429 || over.Header().Get("Retry-After") != "30" || over.Header().Get("RateLimit") != `"read";a=0;w=30` ||
		over.Body.String() != `{"detail":"Too many requests — try again in 30 second(s)"}` {
		t.Errorf("third read = %d %v %s", over.Code, over.Header(), over.Body)
	}
	if got := hit("GET", read, "2.2.2.2", ""); got.Code != 400 {
		t.Errorf("another address = %d", got.Code)
	}

	// Two accounts behind one address each have their own quota; an invented token
	// counts against the address, which is used up.
	alice, _ := s.jwt.create("alice", "a@x", 0)
	bob, _ := s.jwt.create("bob", "b@x", 0)
	for _, c := range []struct {
		token string
		want  int
	}{{alice, 400}, {alice, 400}, {alice, 429}, {bob, 400}, {"invented", 429}} {
		if got := hit("GET", read, "1.1.1.1", c.token); got.Code != c.want {
			t.Errorf("token %.8s = %d, want %d", c.token, got.Code, c.want)
		}
	}

	// Sign-ins and jobs count by address, whatever token is sent.
	for path, limit := range map[string]int{"/auth/login": 10, "/internal/notify-digest": 10} {
		for i := range limit {
			if got := hit("POST", path, "3.3.3.3", alice); got.Code == 429 {
				t.Errorf("%s: request %d refused", path, i+1)
			}
		}
		if got := hit("POST", path, "3.3.3.3", bob); got.Code != 429 {
			t.Errorf("%s over the quota = %d, want 429", path, got.Code)
		}
	}

	// Unknown paths count against the overall quota.
	refused := 0
	for range 700 {
		if hit("GET", "/nope", "4.4.4.4", "").Code == http.StatusTooManyRequests {
			refused++
		}
	}
	if refused < 90 || refused > 100 {
		t.Errorf("%d of 700 requests refused, want about 100", refused)
	}
}

func TestAddressKey(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.7":          "203.0.113.7",
		"::ffff:203.0.113.7":   "::ffff:203.0.113.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2::9":      "2001:db8:1:2::/64",
		"2001:db8:1:3::9":      "2001:db8:1:3::/64",
		"not an address":       "not an address",
	} {
		if got := addressKey(ip); got != want {
			t.Errorf("addressKey(%s) = %s, want %s", ip, got, want)
		}
	}
}

func TestInternalOnly(t *testing.T) {
	t.Setenv("NOTIFY_SECRET", "s3cr3t")
	for secret, want := range map[string]int{"s3cr3t": 200, "wrong": 401, "": 401} {
		r := httptest.NewRequest("POST", "/", nil)
		r.Header.Set("X-Notify-Secret", secret)
		rr := httptest.NewRecorder()
		internalOnly(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })(rr, r)
		if rr.Code != want {
			t.Errorf("secret %q = %d, want %d", secret, rr.Code, want)
		}
	}
}
