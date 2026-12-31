// End-to-end tests: the real server over HTTP against a real database, with
// conferences saved by the scraper's own code. The server connects as the
// restricted `api` role, so a missing grant in schema_base.sql fails here too.
//go:build integration

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"confnotifier/internal/store"
)

// live is one running server and the owner's view of its database.
type live struct {
	t      *testing.T
	db     *store.Pool
	url    string
	google *googleStub
}

func startLive(t *testing.T) *live {
	t.Helper()
	db := testAPIPool(t)
	t.Setenv("JWT_SECRET", "live-test-secret")
	t.Setenv("WEB_CLIENT_ID", "web-client")
	t.Setenv("PUBLIC_RATE_LIMIT", "1000")

	dsn, sep := os.Getenv("DATABASE_URL"), "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	t.Setenv("DATABASE_URL", dsn+sep+"role=api")
	p, err := store.NewPool(context.Background())
	if err != nil {
		t.Fatalf("connect as api: %v", err)
	}

	g := newGoogleStub(t)
	s := NewServer(p)
	s.google.url = g.URL
	srv := httptest.NewServer(s.Handler())
	l := &live{t: t, db: db, url: srv.URL, google: g}
	l.clean()
	t.Cleanup(func() {
		srv.Close()
		p.Close()
		l.clean()
		db.Close()
	})
	return l
}

func (l *live) clean() {
	drainOutbox(l.t, l.db)
	clearDevices(l.t, l.db)
	l.exec("DELETE FROM conferences")
}

func (l *live) exec(sql string, args ...any) {
	l.t.Helper()
	if _, err := l.db.Exec(context.Background(), sql, args...); err != nil {
		l.t.Fatalf("%s: %v", sql, err)
	}
}

func (l *live) count(sql string, args ...any) int {
	l.t.Helper()
	var n int
	if err := l.db.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		l.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// save stores a conference the way the scraper does.
func (l *live) save(conference map[string]any) int {
	l.t.Helper()
	res, err := store.SaveConference(context.Background(), l.db, conference, 0)
	if err != nil {
		l.t.Fatalf("save conference: %v", err)
	}
	return res.ConfID
}

// call sends one request, checks its status, and that a body is JSON.
func (l *live) call(want int, method, path, token, body string) string {
	l.t.Helper()
	req, err := http.NewRequest(method, l.url+path, strings.NewReader(body))
	if err != nil {
		l.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if strings.HasPrefix(path, "/internal/") {
		req.Header.Set("X-Notify-Secret", "test-internal-secret")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		l.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		l.t.Errorf("%s %s = %d %s, want %d", method, path, resp.StatusCode, raw, want)
	}
	if len(raw) > 0 && !json.Valid(raw) {
		l.t.Errorf("%s %s is not JSON: %s", method, path, raw)
	}
	return string(raw)
}

// names lists the conferences of a list response, in order.
func (l *live) names(path, token string) string {
	l.t.Helper()
	var list []struct{ Name string }
	if err := json.Unmarshal([]byte(l.call(200, "GET", path, token, "")), &list); err != nil {
		l.t.Fatalf("%s: %v", path, err)
	}
	var names []string
	for _, c := range list {
		names = append(names, c.Name)
	}
	return strings.Join(names, " ")
}

// login signs in through /auth/login with a Google token and returns the JWT.
func (l *live) login(name string) string {
	l.t.Helper()
	var out struct {
		Token string
		User  struct{ ID, Email, Created_at string }
	}
	raw := l.call(200, "POST", "/auth/login", "", l.loginBody(name))
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out.Token == "" || out.User.ID == "" || out.User.Created_at == "" {
		l.t.Fatalf("login = %s (%v)", raw, err)
	}
	return out.Token
}

func (l *live) loginBody(name string) string {
	return fmt.Sprintf(`{"provider":"google","id_token":%q,"phone_model":"Pixel"}`,
		l.google.token(l.t, "k1", "sub-"+name, name+"@example.org", nil))
}

func inDays(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }

// fcmToken looks like a real one: not a UUID, with ':' '_' and '-'.
func fcmToken(name string) string { return name + "Q3dZ:APA91b" + strings.Repeat("Ab_9-x", 22) }

func (l *live) register(want int, token, device string) {
	l.t.Helper()
	l.call(want, "POST", "/me/devices", token, fmt.Sprintf(`{"fcm_token":%q}`, device))
}

func TestLiveConferences(t *testing.T) {
	l := startLive(t)
	full := l.save(map[string]any{"title": "Full", "website": "https://full.example.org", "date_start": inDays(90),
		"date_end": inDays(92), "city": "Dhaka", "organizer": "BUET", "category": "CSE", "description": "All fields",
		"abstract_deadline": inDays(5), "full_paper_deadline": inDays(25)})
	thin := l.save(map[string]any{"title": "Thin", "website": "https://thin.example.org", "full_paper_deadline": inDays(10)})
	tba := l.save(map[string]any{"title": "TBA", "website": "https://tba.example.org"})
	l.save(map[string]any{"title": "Past", "website": "https://past.example.org", "abstract_deadline": inDays(-9)})
	half := l.save(map[string]any{"title": "Half", "website": "https://half.example.org", "abstract_deadline": inDays(-3), "full_paper_deadline": inDays(7)})

	// Every column, exactly as the app reads it.
	want := fmt.Sprintf(`{"abstract_deadline":%q,"abstract_deadline_previous":null,"category":"CSE","description":"All fields","end_date":%q,`+
		`"full_paper_deadline":%q,"full_paper_deadline_previous":null,"id":%d,"location":"Dhaka","name":"Full",`+
		`"next_deadline":{"date":%q,"label":"Abstract submission","type":"abstract"},"organizer":"BUET","start_date":%q,`+
		`"status":"upcoming","website":"https://full.example.org"}`, inDays(5), inDays(92), inDays(25), full, inDays(5), inDays(90))
	for _, prefix := range []string{"", "/api/v1"} {
		if got := l.call(200, "GET", fmt.Sprintf("%s/conferences/%d", prefix, full), "", ""); got != want {
			t.Errorf("full conference:\n got %s\nwant %s", got, want)
		}
	}
	// The abstract deadline has passed, the full paper one is open: the app is told so.
	got := l.call(200, "GET", fmt.Sprintf("/conferences/%d", half), "", "")
	if next := fmt.Sprintf(`"next_deadline":{"date":%q,"label":"Full paper submission","type":"full_paper"}`, inDays(7)); !strings.Contains(got, next) || !strings.Contains(got, `"status":"upcoming"`) {
		t.Errorf("half: want %s and upcoming in %s", next, got)
	}

	got = l.call(200, "GET", fmt.Sprintf("/conferences/%d", tba), "", "")
	for _, field := range []string{"start_date", "end_date", "status", "next_deadline", "location", "organizer", "category", "abstract_deadline", "description"} {
		if !strings.Contains(got, `"`+field+`":null`) {
			t.Errorf("TBA %s should be null: %s", field, got)
		}
	}

	for path, want := range map[string]string{
		"/conferences":                                        "Half Past TBA Thin Full",
		"/api/v1/conferences?limit=2&offset=1":                "Past TBA",
		"/conferences/upcoming":                               "Full Half Thin",
		"/conferences/upcoming?limit=1&offset=1":              "Half",
		"/api/v1/conferences/calendar?month=" + inDays(5)[:7]: "",
		"/conferences/calendar?month=2001-01":                 "",
	} {
		got := l.names(path, "")
		if strings.Contains(path, inDays(5)[:7]) {
			if !strings.Contains(got, "Full") {
				t.Errorf("%s = %q, want it to list Full", path, got)
			}
		} else if got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}

	for path, status := range map[string]int{
		"/conferences/999999":            404,
		"/conferences/99999999999":       404,
		"/conferences/abc":               400,
		"/conferences?limit=0":           400,
		"/conferences/upcoming?limit=x":  400,
		"/conferences/calendar":          400,
		"/conferences/calendar?month=13": 400,
		"/nope":                          404,
	} {
		l.call(status, "GET", path, "", "")
	}
	l.call(405, "POST", "/conferences", "", "")

	// The verifier's update reaches the app at once.
	if err := store.ApplyDeadlineUpdate(context.Background(), l.db, thin, "full_paper", inDays(20), "Extended"); err != nil {
		t.Fatal(err)
	}
	if got := l.call(200, "GET", fmt.Sprintf("/conferences/%d", thin), "", ""); !strings.Contains(got, inDays(20)) {
		t.Errorf("updated deadline missing: %s", got)
	}
}

func TestLiveAccount(t *testing.T) {
	l := startLive(t)
	conf := l.save(map[string]any{"title": "Conf", "website": "https://c.example.org", "abstract_deadline": inDays(5)})

	alice := l.login("alice")
	l.login("alice") // again: the same account
	if n := l.count("SELECT count(*) FROM users"); n != 1 {
		t.Errorf("%d users after two sign-ins, want 1", n)
	}
	if n := l.count("SELECT count(*) FROM login_events WHERE phone_model = 'Pixel'"); n != 2 {
		t.Errorf("%d login events, want 2", n)
	}
	l.call(409, "POST", "/auth/login", "", fmt.Sprintf(`{"provider":"google","id_token":%q}`,
		l.google.token(t, "k1", "another-sub", "alice@example.org", nil)))
	l.call(400, "POST", "/auth/login", "", "{}")
	l.call(401, "POST", "/auth/login", "", `{"provider":"google","id_token":"x"}`)
	if got := l.call(200, "GET", "/me", alice, ""); !strings.Contains(got, `"email":"alice@example.org"`) {
		t.Errorf("/me = %s", got)
	}
	l.call(401, "GET", "/me", "", "")

	bob := l.login("bob")
	bookmark := fmt.Sprintf("/me/bookmarks/%d", conf)
	l.call(201, "POST", bookmark, alice, "")
	l.call(201, "POST", "/api/v1"+bookmark, alice, "")
	l.call(404, "POST", "/me/bookmarks/999999", alice, "")
	l.call(400, "POST", "/me/bookmarks/x", alice, "")
	l.call(401, "POST", bookmark, "", "")
	if got := l.names("/me/bookmarks", alice); got != "Conf" {
		t.Errorf("alice's bookmarks = %q", got)
	}
	if got := l.names("/me/bookmarks", bob); got != "" {
		t.Errorf("bob's bookmarks = %q", got)
	}
	for token, want := range map[string]string{alice: `"bookmarked":true`, bob: `"bookmarked":false`} {
		if got := l.call(200, "GET", fmt.Sprintf("/conferences/%d", conf), token, ""); !strings.Contains(got, want) {
			t.Errorf("conference = %s, want %s", got, want)
		}
	}
	l.call(204, "DELETE", bookmark, alice, "")
	l.call(204, "DELETE", bookmark, alice, "")
	if n := l.count("SELECT count(*) FROM bookmarks"); n != 0 {
		t.Errorf("%d bookmarks left, want 0", n)
	}

	phone := fcmToken("alice")
	l.register(201, alice, phone)
	l.register(201, alice, phone)
	l.register(409, bob, phone)
	l.register(400, alice, "short")
	l.call(400, "POST", "/me/devices", alice, "{")
	l.call(204, "DELETE", "/me/devices/"+url.PathEscape(phone), bob, "") // not bob's: stays
	if n := l.count("SELECT count(*) FROM device_tokens WHERE fcm_token = $1", phone); n != 1 {
		t.Errorf("alice's device: %d rows, want 1", n)
	}
	l.call(204, "DELETE", "/me/devices/"+url.PathEscape(phone), alice, "")
	if n := l.count("SELECT count(*) FROM device_tokens"); n != 0 {
		t.Errorf("%d devices left, want 0", n)
	}

	// Signing out names the device: only that one stops getting pushes. An old app
	// names none, and every device stops.
	l.register(201, bob, fcmToken("bob1"))
	l.register(201, bob, fcmToken("bob2"))
	l.call(200, "POST", "/auth/logout", bob, fmt.Sprintf(`{"fcm_token":%q}`, fcmToken("bob1")))
	if n := l.count("SELECT count(*) FROM device_tokens WHERE fcm_token = $1", fcmToken("bob2")); n != 1 || l.count("SELECT count(*) FROM device_tokens") != 1 {
		t.Error("signing out one device should remove that device only")
	}
	l.call(401, "GET", "/me", bob, "")
	bob = l.login("bob")
	l.call(200, "POST", "/auth/logout", bob, "")
	if n := l.count("SELECT count(*) FROM device_tokens"); n != 0 {
		t.Errorf("%d devices left after signing out, want 0", n)
	}
	l.call(401, "GET", "/me", bob, "")

	// Deleting the account removes every trace of it, and the address is free again.
	l.call(201, "POST", bookmark, alice, "")
	var aliceID string
	if err := l.db.QueryRow(context.Background(), "SELECT id::text FROM users WHERE email = 'alice@example.org'").Scan(&aliceID); err != nil {
		t.Fatal(err)
	}
	l.call(200, "DELETE", "/me", alice, "")
	l.call(401, "GET", "/me", alice, "")
	for table, column := range map[string]string{"users": "id", "bookmarks": "user_id", "login_events": "user_id", "notification_log": "user_id"} {
		if n := l.count("SELECT count(*) FROM "+table+" WHERE "+column+" = $1", aliceID); n != 0 {
			t.Errorf("%d rows in %s after the account was deleted", n, table)
		}
	}
	l.login("alice")
}

func TestLivePushes(t *testing.T) {
	l := startLive(t)
	soon := l.save(map[string]any{"title": "Soon", "website": "https://soon.example.org", "abstract_deadline": inDays(3)})
	moved := l.save(map[string]any{"title": "Moved", "website": "https://moved.example.org", "abstract_deadline": inDays(20)})
	fresh := l.save(map[string]any{"title": "Fresh", "website": "https://fresh.example.org", "start_date": inDays(90)})
	gone := l.save(map[string]any{"title": "Gone", "website": "https://gone.example.org", "abstract_deadline": inDays(-20)})
	move := func(id int, typ string, day int) {
		if err := store.ApplyDeadlineUpdate(context.Background(), l.db, id, typ, inDays(day), ""); err != nil {
			t.Fatal(err)
		}
	}
	// Moved once before anybody bookmarked it: that is no news to them.
	move(moved, "abstract", 25)
	alice, bob := l.login("alice"), l.login("bob")
	l.register(201, alice, fcmToken("phone"))
	l.register(201, alice, fcmToken("tablet"))
	l.register(201, bob, fcmToken("bob"))
	for _, id := range []int{soon, moved, fresh, gone} {
		l.call(201, "POST", fmt.Sprintf("/me/bookmarks/%d", id), alice, "")
	}
	l.call(201, "POST", fmt.Sprintf("/me/bookmarks/%d", moved), bob, "")
	if got := l.call(200, "POST", "/internal/notify-bookmarks", "", ""); !strings.Contains(got, "No new deadlines") {
		t.Errorf("nothing changed yet: %s", got)
	}

	// One deadline moves, one is announced, one moves to a day that has passed.
	// Alice: two alerts, one push per device. Bob: one.
	move(moved, "abstract", 40)
	move(fresh, "full_paper", 50)
	move(gone, "abstract", -5)
	l.call(201, "POST", fmt.Sprintf("/me/bookmarks/%d", moved), bob, "") // again: must not hide the news
	got := l.call(200, "POST", "/internal/notify-bookmarks", "", "")
	if want := `{"enqueued":3,"logged":3,"ok":true,"targets":5}`; got != want {
		t.Errorf("notify-bookmarks = %s, want %s", got, want)
	}
	date := time.Now().UTC().AddDate(0, 0, 40).Format("2 Jan 2006")
	for body, want := range map[string]int{"New deadlines: Moved, Fresh": 2, "Moved: abstract deadline is now " + date: 1} {
		if n := l.count("SELECT count(*) FROM outbox WHERE status = 'pending' AND device_token LIKE '%:APA91b%' AND body = $1", body); n != want {
			t.Errorf("%d pushes saying %q, want %d", n, body, want)
		}
	}
	if got := l.call(200, "POST", "/internal/notify-bookmarks", "", ""); !strings.Contains(got, "Already sent today") {
		t.Errorf("second notify-bookmarks = %s", got)
	}
	// A restarted server has no memory of today, but the log does.
	if rows, err := bookmarkTargets(context.Background(), l.db); err != nil || len(rows) != 0 {
		t.Errorf("after a restart = %v, %v, want nothing", rows, err)
	}

	drainOutbox(t, l.db)
	if got := l.call(200, "POST", "/internal/notify-scraper-run", "", ""); !strings.Contains(got, `"enqueued":3`) || !strings.Contains(got, ": Soon, abstract") {
		t.Errorf("scraper-run = %s", got)
	}
	if got := l.call(200, "POST", "/internal/notify-digest", "", ""); !strings.Contains(got, `"title":"1 deadline in the next 30 days"`) {
		t.Errorf("digest = %s", got)
	}
	if got := l.call(200, "POST", "/internal/notify-daily", "", ""); !strings.Contains(got, `"ok":true`) {
		t.Errorf("daily = %s", got)
	}
	// A restarted server still knows what went out today.
	restarted := httptest.NewServer(NewServer(l.db).Handler())
	defer restarted.Close()
	l.url = restarted.URL
	for _, path := range []string{"notify-scraper-run", "notify-digest", "notify-daily"} {
		if got := l.call(200, "POST", "/internal/"+path, "", ""); !strings.Contains(got, "Already sent") {
			t.Errorf("%s after a restart = %s", path, got)
		}
	}
	if n := l.count("SELECT count(*) FROM outbox WHERE topic = 'all_users'"); n != 2 {
		t.Errorf("%d broadcasts, want 2", n)
	}
}

// TestLiveDatabaseTrouble: a health check never uses up the pool, and a database
// that is gone is a 503, not "no conferences" or "signed out".
func TestLiveDatabaseTrouble(t *testing.T) {
	l := startLive(t)
	token := l.login("alice")
	for range 30 {
		l.call(200, "GET", "/health", "", "")
	}
	l.call(200, "GET", "/conferences", "", "")

	proxied, cut := proxiedDatabase(t)
	p, err := store.NewPool(context.Background())
	if err != nil {
		t.Fatalf("connect through %s: %v", proxied, err)
	}
	defer p.Close()
	srv := httptest.NewServer(NewServer(p).Handler())
	defer srv.Close()
	l.url = srv.URL
	l.call(200, "GET", "/me", token, "")
	cut()
	for _, path := range []string{"/health", "/conferences", "/conferences/upcoming", "/conferences/1", "/me", "/me/bookmarks"} {
		l.call(503, "GET", path, token, "")
	}
	l.call(503, "POST", "/internal/notify-bookmarks", "", "")
}

// proxiedDatabase points DATABASE_URL at a proxy in front of the database. cut
// drops every connection and refuses new ones, as in an outage.
func proxiedDatabase(t *testing.T) (address string, cut func()) {
	t.Helper()
	dsn, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	database := dsn.Host
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done, stop := context.WithCancel(context.Background())
	cut = func() {
		stop()
		ln.Close()
	}
	t.Cleanup(cut)
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", database)
			if err != nil {
				client.Close()
				return
			}
			context.AfterFunc(done, func() { client.Close(); server.Close() })
			go func() { _, _ = io.Copy(server, client) }()
			go func() { _, _ = io.Copy(client, server) }()
		}
	}()
	dsn.Host = ln.Addr().String()
	t.Setenv("DATABASE_URL", dsn.String())
	return dsn.Host, cut
}

// TestLiveSignInIsAtomic: a sign-in that cannot be recorded creates no half-made
// account, and many first sign-ins at once make one.
func TestLiveSignInIsAtomic(t *testing.T) {
	l := startLive(t)
	l.exec("CREATE OR REPLACE FUNCTION test_break_login() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'broken'; END $$")
	l.exec("CREATE TRIGGER test_break_login BEFORE INSERT ON login_events FOR EACH ROW EXECUTE FUNCTION test_break_login()")
	l.call(500, "POST", "/auth/login", "", l.loginBody("alice"))
	l.exec("DROP TRIGGER test_break_login ON login_events")
	if n := l.count("SELECT count(*) FROM users"); n != 0 {
		t.Errorf("%d users after a failed sign-in, want 0", n)
	}

	body := l.loginBody("alice")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { l.call(200, "POST", "/auth/login", "", body) })
	}
	wg.Wait()
	if users, logins := l.count("SELECT count(*) FROM users"), l.count("SELECT count(*) FROM login_events"); users != 1 || logins != 8 {
		t.Errorf("%d users and %d logins, want 1 and 8", users, logins)
	}
}

// TestLiveQueueingWakesTheWorker: a job that queued pushes leaves a signal, and a
// repeat that queued nothing does not.
func TestLiveQueueingWakesTheWorker(t *testing.T) {
	l := startLive(t)
	if got := l.call(200, "POST", "/internal/notify-digest", "", ""); !strings.Contains(got, noDeadline) {
		t.Errorf("without a deadline = %s", got)
	}
	l.save(map[string]any{"title": "Soon", "website": "https://soon.example.org", "abstract_deadline": inDays(3)})
	s := NewServer(l.db)
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	l.url = srv.URL
	woken := func() bool {
		l.call(200, "POST", "/internal/notify-digest", "", "")
		select {
		case <-s.PushQueued():
			return true
		default:
			return false
		}
	}
	if !woken() {
		t.Error("the first digest should wake the worker")
	}
	if woken() {
		t.Error("a repeat queued nothing, so there is nothing to wake for")
	}
}
