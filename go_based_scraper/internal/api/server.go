// REST API server: wiring, route registration, graceful shutdown.
package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"confnotifier/internal/store"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 30 * time.Second
)

// Server holds the shared dependencies for all handlers.
type Server struct {
	pool     *store.Pool
	jwt      *jwtManager
	google   *googleKeys
	firebase firebaseAuth

	// Rate limits; see policies.
	guard, read, write, login, internal *rateLimiter

	// pushQueued gets a signal after pushes were added to the outbox.
	pushQueued chan struct{}
}

// NewServer builds a server over an existing DB pool. It only queues pushes, in the
// outbox; a push worker delivers them (cmd/confnotifier/worker.go).
func NewServer(p *store.Pool) *Server {
	guard, read, write, login, internal := policies()
	return &Server{
		pushQueued: make(chan struct{}, 1),
		pool:       p,
		jwt:        newJWTManager(),
		google:     &googleKeys{url: googleKeysURL},
		guard:      newRateLimiter(guard),
		read:       newRateLimiter(read),
		write:      newRateLimiter(write),
		login:      newRateLimiter(login),
		internal:   newRateLimiter(internal),
	}
}

// Handler returns the fully-wired HTTP handler (middleware + routes).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.Register(mux)
	return middleware(s.limited(s.guard, jsonErrors(mux).ServeHTTP))
}

// Register wires every route onto the mux. The app's routes are served twice: at
// their unversioned path (the existing Android contract) and under /api/v1; both
// count against the same quota. The /internal routes are for scheduled jobs, not
// clients, so they have no version.
func (s *Server) Register(mux *http.ServeMux) {
	route := func(pattern string, rl *rateLimiter, h http.HandlerFunc) {
		method, path, _ := strings.Cut(pattern, " ")
		if rl != nil {
			h = s.limited(rl, h)
		}
		mux.HandleFunc(method+" "+path, h)
		mux.HandleFunc(method+" /api/v1"+path, h)
	}
	route("GET /ping", nil, handlePing) // polled, so only guard applies, as for /health
	route("GET /health", nil, s.handleHealth)

	route("POST /auth/login", s.login, s.handleLogin)
	route("POST /auth/logout", s.write, s.authMiddleware(s.handleLogout))

	route("GET /me", s.read, s.authMiddleware(s.handleMe))
	route("DELETE /me", s.write, s.authMiddleware(s.handleDeleteMe))

	route("GET /conferences", s.read, s.handleConferences)
	route("GET /conferences/calendar", s.read, s.handleCalendar)
	route("GET /conferences/upcoming", s.read, s.handleUpcoming)
	route("GET /conferences/{conf_id}", s.read, s.handleConference)

	route("GET /me/bookmarks", s.read, s.authMiddleware(s.handleListBookmarks))
	route("POST /me/bookmarks/{conf_id}", s.write, s.authMiddleware(s.handleAddBookmark))
	route("DELETE /me/bookmarks/{conf_id}", s.write, s.authMiddleware(s.handleRemoveBookmark))

	route("POST /me/devices", s.write, s.authMiddleware(s.handleUpsertDevice))
	route("DELETE /me/devices/{token}", s.write, s.authMiddleware(s.handleDeleteDevice))

	job := func(path string, h http.HandlerFunc) {
		mux.HandleFunc("POST /internal/"+path, s.limited(s.internal, internalOnly(h)))
	}
	job("notify-scraper-run", s.handleScraperRun)
	job("notify-bookmarks", s.handleNotifyBookmarks)
	job("notify-digest", s.handleNotifyDigest)
	job("notify-daily", s.handleNotifyDaily)
	job("notify-update", s.handleNotifyUpdate)
}

// jsonErrors answers an unknown path (404) or a wrong method (405) with the same
// JSON error body as every handler; the mux itself would answer in plain text.
func jsonErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		answer := &headerRecorder{header: http.Header{}}
		h.ServeHTTP(answer, r)
		if answer.status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", answer.header.Get("Allow"))
			writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}
		writeError(w, http.StatusNotFound, "Not found")
	})
}

// headerRecorder keeps a response's status and headers and drops its body.
type headerRecorder struct {
	header http.Header
	status int
}

func (h *headerRecorder) Header() http.Header         { return h.header }
func (h *headerRecorder) Write(b []byte) (int, error) { return len(b), nil }
func (h *headerRecorder) WriteHeader(status int)      { h.status = status }

// Start runs the server and blocks until SIGINT/SIGTERM, then shuts down.
func (s *Server) Start() error {
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%s", port()),
		Handler:           s.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    1 << 20,
	}
	errc := make(chan error, 1)
	go func() {
		fmt.Printf("api: listening on %s\n", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errc <- err
		}
	}()
	select {
	case err := <-errc:
		return err
	case sig := <-chanSignal():
		fmt.Printf("api: received %v, shutting down\n", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(ctx)
	}
}
