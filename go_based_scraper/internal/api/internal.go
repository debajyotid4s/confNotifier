// Internal endpoints called by scheduled jobs, gated by a shared secret.
//
//	POST /internal/notify-scraper-run  after a scraper pass: digest push to every device
//	POST /internal/notify-bookmarks    per-user alerts for bookmarked deadlines
//	POST /internal/notify-digest       the daily push to every app
//	POST /internal/notify-daily        digest and bookmark alerts in one call
//	POST /internal/notify-update       a new version of the app, to every app
//
// They only queue pushes in the outbox; the push worker delivers them. Each runs
// once per window (store.RunOnce), so a cron misfire, two calls at the same time or
// a restart cannot repeat a push.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"confnotifier/internal/store"
)

const (
	pushTitle  = "Call4Paper"
	noDeadline = "No open deadline"
	// broadcastTopic is the FCM topic every installed app subscribes to.
	broadcastTopic = "all_users"
)

// internalOnly gates a handler on the shared NOTIFY_SECRET. The rate limit comes
// first, so the secret cannot be guessed at speed.
func internalOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !internalAuthorized(r) {
			writeError(w, http.StatusUnauthorized, "Invalid internal secret")
			return
		}
		next(w, r)
	}
}

// internalAuthorized reports whether the request carries the notify secret.
func internalAuthorized(r *http.Request) bool {
	want := os.Getenv("NOTIFY_SECRET")
	got := r.Header.Get("X-Notify-Secret")
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// startOfDay is midnight UTC, the start of the window of a daily push.
func startOfDay() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

// PushQueued signals that pushes are waiting in the outbox, for a worker in this
// process. Signals that nobody took yet are merged into one.
func (s *Server) PushQueued() <-chan struct{} { return s.pushQueued }

// queueOnce runs a job that queues pushes, at most once since the given time, and
// then wakes the push worker.
func (s *Server) queueOnce(ctx context.Context, task string, since time.Time, job func(pgx.Tx) (bool, error)) (bool, error) {
	ran, err := store.RunOnce(ctx, s.pool, task, since, job)
	if ran {
		select {
		case s.pushQueued <- struct{}{}:
		default:
		}
	}
	return ran, err
}

// broadcastOnce queues the daily digest for every installed app, unless this task
// already did today.
func (s *Server) broadcastOnce(ctx context.Context, task, title, body string) (bool, error) {
	topic, payload := broadcastTopic, digestData
	return s.queueOnce(ctx, task, startOfDay(), func(tx pgx.Tx) (bool, error) {
		_, err := store.EnqueueOutbox(ctx, tx, "digest", body, nil, &topic, &title, &payload, nil)
		return true, err
	})
}

// digestData makes a tap open the list of upcoming conferences.
var digestData = pushData(map[string]string{"type": "daily_digest", "screen": "upcoming"})

// pushData encodes a push's data fields. A string map always encodes.
func pushData(data map[string]string) string {
	b, _ := json.Marshal(data)
	return string(b)
}

// handleScraperRun queues one digest push per registered device, at most hourly.
func (s *Server) handleScraperRun(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	message, devices := "Already sent within the hour", 0
	title, body, err := dailyDigest(ctx, s.pool)
	if err != nil {
		writeDBError(w, "digest", err)
		return
	}
	if title == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "devices": 0, "enqueued": 0, "message": noDeadline})
		return
	}
	_, err = s.queueOnce(ctx, "push:scraper-run", time.Now().Add(-time.Hour), func(tx pgx.Tx) (bool, error) {
		tokens, err := allDeviceTokens(ctx, tx)
		if err != nil {
			return false, err
		}
		if len(tokens) == 0 {
			message = "No devices"
			return false, nil
		}
		message, devices = body, len(tokens)
		pushes := make([]store.Push, 0, len(tokens))
		for _, token := range tokens {
			pushes = append(pushes, store.Push{Kind: "digest", Title: title, Body: body, Data: digestData, DeviceToken: token})
		}
		return true, store.EnqueuePushes(ctx, tx, pushes, nil)
	})
	if err != nil {
		writeDBError(w, "queue digest pushes", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "devices": devices, "enqueued": devices, "message": message})
}

// handleNotifyDigest broadcasts the daily digest to the topic. A day without an open
// deadline has none.
func (s *Server) handleNotifyDigest(w http.ResponseWriter, r *http.Request) {
	title, body, err := dailyDigest(r.Context(), s.pool)
	if err != nil {
		writeDBError(w, "digest", err)
		return
	}
	if title == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": false, "message": noDeadline})
		return
	}
	sent, err := s.broadcastOnce(r.Context(), "push:digest", title, body)
	if err != nil {
		writeDBError(w, "queue digest", err)
		return
	}
	if !sent {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": false, "message": "Already sent today"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "sent": true, "topic": broadcastTopic, "title": title, "body": body,
	})
}

// handleNotifyDaily broadcasts the digest, then queues the bookmark alerts. When
// only the alerts fail, the digest is not repeated: "ok" is false and
// /internal/notify-bookmarks can be called again.
func (s *Server) handleNotifyDaily(w http.ResponseWriter, r *http.Request) {
	title, body, err := dailyDigest(r.Context(), s.pool)
	if err != nil {
		writeDBError(w, "digest", err)
		return
	}
	sent := title == "" // nothing to broadcast, but there may be alerts
	if !sent {
		sent, err = s.broadcastOnce(r.Context(), "push:daily", title, body)
	}
	if err != nil {
		writeDBError(w, "queue digest", err)
		return
	}
	if !sent {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sent": false, "message": "Already sent today"})
		return
	}
	bookmarks, err := s.queueBookmarkAlerts(r.Context())
	if err != nil {
		logDBError("bookmark alerts", err)
		bookmarks = map[string]any{"ok": false, "error": "Could not queue bookmark alerts"}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": err == nil, "broadcast": map[string]any{"sent": true, "body": body}, "bookmarks": bookmarks,
	})
}
