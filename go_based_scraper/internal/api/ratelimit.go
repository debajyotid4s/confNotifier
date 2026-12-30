// Rate limiting: a token bucket per client and policy, reported with the IETF
// RateLimit header fields (draft-ietf-httpapi-ratelimit-headers-12) and, on a 429,
// Retry-After.
//
// The buckets live in memory. That is exact while the API runs as one instance
// (render.yaml); several instances would each allow the full quota.
package api

import (
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

// policy is a quota: limit requests per window, refilled evenly, so a client may
// use it as one burst but not exceed the rate over time.
type policy struct {
	name   string
	limit  int
	window time.Duration
	// byUser counts a signed-in caller by account, so that people behind one
	// mobile carrier address do not use up each other's quota.
	byUser bool
}

// The quotas. Every request also counts against guard, whatever its path. Reading needs
// no account, and a mobile carrier puts many phones behind one address, so read is
// generous.
func policies() (guard, read, write, login, internal policy) {
	return policy{name: "all", limit: 600, window: time.Minute},
		policy{name: "read", limit: envInt("PUBLIC_RATE_LIMIT", 300),
			window: time.Duration(envInt("PUBLIC_RATE_WINDOW", 60)) * time.Second, byUser: true},
		policy{name: "write", limit: 30, window: time.Minute, byUser: true},
		policy{name: "login", limit: 10, window: time.Minute},
		policy{name: "internal", limit: 10, window: 5 * time.Minute}
}

// maxBuckets bounds the memory of one limiter. Beyond it new clients share one
// bucket until old ones are forgotten.
const maxBuckets = 50_000

// bucket is one client's remaining quota at a point in time.
type bucket struct {
	tokens float64
	at     time.Time
}

// rateLimiter applies one policy. Safe for concurrent use.
type rateLimiter struct {
	policy
	now func() time.Time

	mu      sync.Mutex
	buckets map[string]bucket
	pruned  time.Time
}

func newRateLimiter(p policy) *rateLimiter {
	p.limit = max(p.limit, 1)
	p.window = max(p.window, time.Second)
	return &rateLimiter{policy: p, now: time.Now, buckets: map[string]bucket{}}
}

// quota is a client's state after one request.
type quota struct {
	allowed   bool
	available int           // requests left right now
	wait      time.Duration // allowed: until the quota is full; refused: until the next request may pass
}

// take counts one request of a client.
func (rl *rateLimiter) take(client string) quota {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := rl.now()
	rl.prune(now)
	b, known := rl.buckets[client]
	if !known && len(rl.buckets) >= maxBuckets {
		client = "" // shared
		b, known = rl.buckets[client]
	}
	if !known {
		b = bucket{tokens: float64(rl.limit), at: now}
	}
	perToken := rl.window / time.Duration(rl.limit)
	b.tokens = min(float64(rl.limit), b.tokens+float64(now.Sub(b.at))/float64(perToken))
	b.at = now
	q := quota{allowed: b.tokens >= 1}
	if q.allowed {
		b.tokens--
		q.wait = time.Duration((float64(rl.limit) - b.tokens) * float64(perToken))
	} else {
		q.wait = time.Duration((1 - b.tokens) * float64(perToken))
	}
	q.available = int(b.tokens)
	rl.buckets[client] = b
	return q
}

// prune forgets, once per window, the clients whose quota is full again.
func (rl *rateLimiter) prune(now time.Time) {
	if now.Sub(rl.pruned) < rl.window {
		return
	}
	rl.pruned = now
	for client, b := range rl.buckets {
		if now.Sub(b.at) >= rl.window {
			delete(rl.buckets, client)
		}
	}
}

// admit counts the request, sets the RateLimit headers, and answers 429 when the
// quota is used up. It reports whether the request may go on.
func (rl *rateLimiter) admit(w http.ResponseWriter, client string) bool {
	q := rl.take(client)
	seconds := strconv.Itoa(max(1, int(math.Ceil(q.wait.Seconds()))))
	w.Header().Set("RateLimit-Policy", fmt.Sprintf(`"%s";q=%d;w=%d`, rl.name, rl.limit, int(rl.window.Seconds())))
	w.Header().Set("RateLimit", fmt.Sprintf(`"%s";a=%d;w=%s`, rl.name, q.available, seconds))
	if !q.allowed {
		w.Header().Set("Retry-After", seconds)
		writeError(w, http.StatusTooManyRequests, "Too many requests — try again in "+seconds+" second(s)")
	}
	return q.allowed
}

// limited applies a policy to a handler.
func (s *Server) limited(rl *rateLimiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if rl.admit(w, s.clientKey(r, rl.byUser)) {
			next(w, r)
		}
	}
}

// clientKey names who a request counts against: the account of a correctly signed
// token, else the address. Checking the signature needs no database, and an
// invented token cannot escape its address.
func (s *Server) clientKey(r *http.Request, byUser bool) string {
	if byUser {
		if token := bearerToken(r); token != "" {
			if p, err := s.jwt.decode(token); err == nil {
				return "user:" + p.Sub
			}
		}
	}
	return "ip:" + addressKey(clientIP(r))
}

// addressKey groups IPv6 addresses by /64, the smallest network one customer
// gets, because its owner can use any address in it.
func addressKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Unmap().Is4() {
		return ip
	}
	network, _ := addr.WithZone("").Prefix(64)
	return network.String()
}
