// Integration tests for the internal notify endpoints now that they produce
// durable outbox rows instead of sending FCM directly. The worker delivers
// asynchronously, so these assert on what gets enqueued (kind, target, status),
// not on FCM delivery.
//go:build integration

package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"confnotifier/internal/store"
)

func testAPIPool(t *testing.T) *store.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("NOTIFY_SECRET", "test-internal-secret")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, err := store.NewPool(ctx)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	return p
}

func drainOutbox(t *testing.T, p *store.Pool) {
	t.Helper()
	if _, err := p.Exec(context.Background(), "DELETE FROM outbox"); err != nil {
		t.Fatalf("drain outbox: %v", err)
	}
	// And forget what was already sent today.
	if _, err := p.Exec(context.Background(), "DELETE FROM daily_tasks WHERE task_name LIKE 'push:%'"); err != nil {
		t.Fatalf("clear push tasks: %v", err)
	}
}

// seedDevice inserts a throwaway user with one device token.
func seedDevice(t *testing.T, p *store.Pool) {
	t.Helper()
	tok := uuid4()
	ctx := context.Background()
	if _, err := p.Exec(ctx,
		"INSERT INTO users (id, email, username) VALUES ($1,$2,$3) "+
			"ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email",
		tok, tok+"@t.test", "u-"+tok); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := p.Exec(ctx,
		"INSERT INTO device_tokens (id, user_id, fcm_token) VALUES (gen_random_uuid(),$1,$2) "+
			"ON CONFLICT (fcm_token) DO NOTHING", tok, fcmToken(tok)); err != nil {
		t.Fatalf("seed token: %v", err)
	}
}

// uuid4 returns a random RFC4122 v4 UUID string.
func uuid4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x0f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// clearDevices removes all device tokens so allDeviceTokens returns only what
// this test seeds (the shared test DB may hold tokens from earlier runs).
func clearDevices(t *testing.T, p *store.Pool) {
	t.Helper()
	if _, err := p.Exec(context.Background(), "DELETE FROM device_tokens"); err != nil {
		t.Fatalf("clear devices: %v", err)
	}
	if _, err := p.Exec(context.Background(), "DELETE FROM users"); err != nil {
		t.Fatalf("clear users: %v", err)
	}
}

type outboxRow struct {
	ID          int64
	Kind        string
	DeviceToken sql.NullString
	Topic       sql.NullString
	Status      string
	Data        sql.NullString
}

func scanOutbox(t *testing.T, p *store.Pool, where string, args ...any) []outboxRow {
	t.Helper()
	q := "SELECT id, kind, device_token, topic, status, data FROM outbox " + where + " ORDER BY id"
	rows, err := p.Query(context.Background(), q, args...)
	if err != nil {
		t.Fatalf("query outbox (%s): %v", where, err)
	}
	defer rows.Close()
	var out []outboxRow
	for rows.Next() {
		var r outboxRow
		if err := rows.Scan(&r.ID, &r.Kind, &r.DeviceToken, &r.Topic, &r.Status, &r.Data); err != nil {
			t.Fatalf("scan outbox: %v", err)
		}
		out = append(out, r)
	}
	return out
}

func post(t *testing.T, h http.Handler, path, secret string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", path, nil)
	if secret != "" {
		req.Header.Set("X-Notify-Secret", secret)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

// TestScraperRunEnqueuesOneRowPerDevice: the scraper-run endpoint enqueues one
// digest row per device token (targeted, device_token set, topic NULL) and
// reports the enqueued count. The worker sends them.
func TestScraperRunEnqueuesOneRowPerDevice(t *testing.T) {
	p := testAPIPool(t)
	drainOutbox(t, p)
	clearDevices(t, p)
	defer drainOutbox(t, p)
	defer clearDevices(t, p)

	seedDevice(t, p)
	seedDevice(t, p)
	h := NewServer(p).Handler()

	rr := post(t, h, "/internal/notify-scraper-run", "test-internal-secret")
	if rr.Code != http.StatusOK {
		t.Fatalf("scraper-run = %d, want 200", rr.Code)
	}
	rows := scanOutbox(t, p, "WHERE kind = 'digest' AND device_token IS NOT NULL")
	if len(rows) != 2 {
		t.Fatalf("enqueued %d targeted digest rows, want 2", len(rows))
	}
	for _, r := range rows {
		if r.Topic.Valid {
			t.Errorf("row %d has topic set, want NULL for a targeted push", r.ID)
		}
		if r.Status != "pending" {
			t.Errorf("row %d status = %q, want pending (undelivered, worker will send)", r.ID, r.Status)
		}
	}
}

// TestDigestEnqueuesOneTopicRow: the digest endpoint enqueues a single topic
// broadcast row (topic set, device_token NULL).
func TestDigestEnqueuesOneTopicRow(t *testing.T) {
	p := testAPIPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)

	h := NewServer(p).Handler()

	rr := post(t, h, "/internal/notify-digest?time_of_day=evening", "test-internal-secret")
	if rr.Code != http.StatusOK {
		t.Fatalf("digest = %d, want 200", rr.Code)
	}
	rows := scanOutbox(t, p, "WHERE kind = 'digest' AND topic IS NOT NULL")
	if len(rows) != 1 {
		t.Fatalf("enqueued %d topic rows, want 1", len(rows))
	}
	if rows[0].DeviceToken.Valid {
		t.Error("topic row has device_token set, want NULL")
	}
	if rows[0].Status != "pending" {
		t.Errorf("topic row status = %q, want pending", rows[0].Status)
	}
}

// TestDigestRejectsBadTimeOfDay: invalid time_of_day is rejected before any
// enqueue.
func TestDigestRejectsBadTimeOfDay(t *testing.T) {
	p := testAPIPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)

	h := NewServer(p).Handler()
	rr := post(t, h, "/internal/notify-digest?time_of_day=noon", "test-internal-secret")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("digest bad time_of_day = %d, want 400", rr.Code)
	}
	if rows := scanOutbox(t, p, ""); len(rows) != 0 {
		t.Fatalf("enqueued %d rows on a rejected request, want 0", len(rows))
	}
}

// TestDigestIsIdempotentWithinDay: a second digest for the same time_of_day on
// the same day is a no-op (marker), so no second topic row is enqueued.
func TestDigestIsIdempotentWithinDay(t *testing.T) {
	p := testAPIPool(t)
	drainOutbox(t, p)
	defer drainOutbox(t, p)

	h := NewServer(p).Handler()
	if rr := post(t, h, "/internal/notify-digest?time_of_day=morning", "test-internal-secret"); rr.Code != http.StatusOK {
		t.Fatalf("first digest = %d, want 200", rr.Code)
	}
	if rr := post(t, h, "/internal/notify-digest?time_of_day=morning", "test-internal-secret"); rr.Code != http.StatusOK {
		t.Fatalf("second digest = %d, want 200", rr.Code)
	}
	rows := scanOutbox(t, p, "WHERE kind = 'digest' AND topic IS NOT NULL")
	if len(rows) != 1 {
		t.Fatalf("enqueued %d topic rows across two same-day calls, want 1 (idempotent)", len(rows))
	}
}

// seedBookmarkTarget seeds one user + device + bookmark + a conference whose
// abstract deadline is within a week, so notify-bookmarks produces one target.
func seedBookmarkTarget(t *testing.T, p *store.Pool) {
	t.Helper()
	ctx := context.Background()
	tok := uuid4()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	deadline := today.Add(3 * 24 * time.Hour)

	var cid int
	err := p.QueryRow(ctx,
		"INSERT INTO conferences (title, website, date_start) VALUES ($1,$2,$3) RETURNING id",
		"Conf "+tok, "https://conf.test/"+tok, today).Scan(&cid)
	if err != nil {
		t.Fatalf("seed conference: %v", err)
	}
	if _, err := p.Exec(ctx,
		"INSERT INTO users (id, email, username) VALUES ($1,$2,$3) "+
			"ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email",
		tok, tok+"@t.test", "u-"+tok); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := p.Exec(ctx,
		"INSERT INTO device_tokens (id, user_id, fcm_token) VALUES (gen_random_uuid(),$1,$2) "+
			"ON CONFLICT (fcm_token) DO NOTHING", tok, fcmToken(tok)); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	if _, err := p.Exec(ctx,
		"INSERT INTO bookmarks (user_id, conference_id) VALUES ($1,$2) ON CONFLICT DO NOTHING",
		tok, cid); err != nil {
		t.Fatalf("seed bookmark: %v", err)
	}
	if _, err := p.Exec(ctx,
		"UPDATE conferences SET abstract_deadline = $1 WHERE id = $2", deadline, cid); err != nil {
		t.Fatalf("seed deadline: %v", err)
	}
}

// TestBookmarksEnqueuesOneRowPerTarget: notify-bookmarks enqueues one targeted
// row per target device (kind='bookmarks', device_token set, data JSON present),
// to be delivered by the worker.
func TestBookmarksEnqueuesOneRowPerTarget(t *testing.T) {
	p := testAPIPool(t)
	drainOutbox(t, p)
	clearDevices(t, p)
	defer drainOutbox(t, p)
	defer clearDevices(t, p)

	seedBookmarkTarget(t, p)
	h := NewServer(p).Handler()

	rr := post(t, h, "/internal/notify-bookmarks", "test-internal-secret")
	if rr.Code != http.StatusOK {
		t.Fatalf("bookmarks = %d, want 200", rr.Code)
	}
	rows := scanOutbox(t, p, "WHERE kind = 'bookmarks' AND device_token IS NOT NULL")
	if len(rows) != 1 {
		t.Fatalf("enqueued %d bookmark rows, want 1", len(rows))
	}
	r := rows[0]
	if r.Status != "pending" {
		t.Errorf("bookmark row status = %q, want pending", r.Status)
	}
	if !r.Data.Valid {
		t.Error("bookmark row has no data JSON payload")
	}
}
