//go:build integration

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestUpdatePush: a version is announced to the topic once, with what both the old and
// the new versions of the app need for a tap.
func TestUpdatePush(t *testing.T) {
	p := testAPIPool(t)
	drainOutbox(t, p)
	forget := func() {
		_, _ = p.Exec(context.Background(), "DELETE FROM daily_tasks WHERE task_name LIKE 'push:update:%'")
	}
	forget()
	defer forget()
	defer drainOutbox(t, p)
	h := NewServer(p).Handler()
	send := func(secret, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/internal/notify-update", strings.NewReader(body))
		r.Header.Set("X-Notify-Secret", secret)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr
	}

	if rr := send("wrong", `{"version":"1.3.1"}`); rr.Code != http.StatusUnauthorized {
		t.Errorf("wrong secret = %d", rr.Code)
	}
	for _, bad := range []string{``, `{}`, `{"version":"v1.3.1"}`, `{"version":"1.3.1 <b>"}`} {
		if rr := send("test-internal-secret", bad); rr.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", bad, rr.Code)
		}
	}
	h = NewServer(p).Handler() // a restart: fresh limits, and it still knows what was sent
	for _, c := range []struct{ version, want string }{
		{"1.3.1", `"sent":true`}, {"1.3.1", `"sent":false`}, {"1.4.0", `"sent":true`}, {"1.3.1", `"sent":false`},
	} {
		if rr := send("test-internal-secret", `{"version":"`+c.version+`"}`); rr.Code != 200 || !strings.Contains(rr.Body.String(), c.want) {
			t.Errorf("%s: %d %s, want %s", c.version, rr.Code, rr.Body, c.want)
		}
	}

	rows := scanOutbox(t, p, "WHERE kind = 'update' AND topic = 'all_users' AND device_token IS NULL")
	if len(rows) != 2 {
		t.Fatalf("%d pushes, want one per version", len(rows))
	}
	var title, body, raw string
	if err := p.QueryRow(context.Background(), "SELECT title, body, data FROM outbox WHERE kind = 'update' ORDER BY id LIMIT 1").Scan(&title, &body, &raw); err != nil {
		t.Fatal(err)
	}
	var data map[string]string
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	if title != "Call4Paper 1.3.1 is out" || !strings.Contains(body, releaseURL) {
		t.Errorf("title %q, body %q", title, body)
	}
	if data["type"] != "update" || data["version"] != "1.3.1" || data["link"] != releaseURL {
		t.Errorf("data = %v", data)
	}

	// The tap of an app before 1.3.1 opens this "conference".
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/conferences/"+data["conference_id"], nil))
	var page map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &page); err != nil || rr.Code != 200 {
		t.Fatalf("page = %d %s", rr.Code, rr.Body)
	}
	if page["website"] != releaseURL || page["name"] == "" || page["id"] != float64(updatePage) {
		t.Errorf("page = %v", page)
	}
}
