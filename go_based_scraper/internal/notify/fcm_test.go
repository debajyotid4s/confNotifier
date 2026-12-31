package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	firebase "firebase.google.com/go/v4"
	"google.golang.org/api/option"

	"confnotifier/internal/firebaseapp"
)

// fcmStub is Google's FCM HTTP v1 endpoint: it keeps the last request and answers
// with the given status and body.
func fcmStub(t *testing.T, status int, answer string) (*fcmPusher, *map[string]any) {
	t.Helper()
	got := map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got["path"] = r.URL.Path
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	app, err := firebase.NewApp(context.Background(), &firebase.Config{ProjectID: "call4paper"},
		option.WithEndpoint(srv.URL), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	client, err := app.Messaging(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return &fcmPusher{client}, &got
}

func fcmError(status, code string) string {
	return `{"error":{"status":"` + status + `","message":"m","details":[{` +
		`"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"` + code + `"}]}}`
}

// TestFCMRequest checks what Google receives, for a device and for the topic.
func TestFCMRequest(t *testing.T) {
	p, got := fcmStub(t, 200, `{"name":"projects/call4paper/messages/1"}`)
	for _, c := range []struct {
		push Push
		want []string
	}{
		{Push{Token: "tok:APA91b", Title: "T", Body: "B", Data: map[string]string{"type": "deadline_change", "conference_id": "7"}},
			[]string{`"token":"tok:APA91b"`, `"title":"T"`, `"body":"B"`, `"conference_id":"7"`, `"channel_id":"bookmarks"`, `"priority":"high"`, `"ttl":"43200s"`}},
		{Push{Topic: "all_users", Title: "T", Body: "B", Data: map[string]string{"type": "daily_digest"}},
			[]string{`"topic":"all_users"`, `"channel_id":"daily"`, `"tag":"daily"`, `"priority":"normal"`}},
	} {
		if err := p.Send(context.Background(), c.push); err != nil {
			t.Fatal(err)
		}
		if path := (*got)["path"]; !strings.HasSuffix(path.(string), "/projects/call4paper/messages:send") {
			t.Errorf("path = %v", path)
		}
		sent, _ := json.Marshal((*got)["message"])
		for _, want := range c.want {
			if !strings.Contains(string(sent), want) {
				t.Errorf("want %s in %s", want, sent)
			}
		}
	}
}

// TestFCMUpdate: the news of a version has no notification part, so that the app shows it
// itself, and waits four weeks for a phone that is offline.
func TestFCMUpdate(t *testing.T) {
	p, got := fcmStub(t, 200, `{"name":"projects/call4paper/messages/1"}`)
	err := p.Send(context.Background(), Push{Topic: "all_users", Title: "T", Body: "B",
		Data: map[string]string{"type": "update", "version": "1.3.1"}})
	if err != nil {
		t.Fatal(err)
	}
	sent, _ := json.Marshal((*got)["message"])
	for _, want := range []string{`"topic":"all_users"`, `"title":"T"`, `"body":"B"`, `"version":"1.3.1"`, `"priority":"high"`, `"ttl":"2419200s"`, `"collapse_key":"update"`} {
		if !strings.Contains(string(sent), want) {
			t.Errorf("want %s in %s", want, sent)
		}
	}
	if strings.Contains(string(sent), `"notification"`) {
		t.Errorf("Android would show it, not the app: %s", sent)
	}
}

// TestFCMErrors: only a token Google calls unregistered is dead. The device is kept
// when the fault is in the message, the project or Google.
func TestFCMErrors(t *testing.T) {
	for _, c := range []struct {
		http         int
		status, code string
		dead         bool
	}{
		{404, "NOT_FOUND", "UNREGISTERED", true},
		{400, "INVALID_ARGUMENT", "INVALID_ARGUMENT", false},
		{403, "PERMISSION_DENIED", "SENDER_ID_MISMATCH", false},
		{429, "RESOURCE_EXHAUSTED", "QUOTA_EXCEEDED", false},
	} {
		p, _ := fcmStub(t, c.http, fcmError(c.status, c.code))
		err := p.Send(context.Background(), Push{Token: "tok", Body: "B"})
		if err == nil || errors.Is(err, ErrDeadToken) != c.dead {
			t.Errorf("%s: %v, dead should be %v", c.code, err, c.dead)
		}
	}
}

func TestFCMNotConfigured(t *testing.T) {
	t.Setenv("FIREBASE_SERVICE_ACCOUNT_JSON", "")
	t.Setenv("FIREBASE_SERVICE_ACCOUNT_JSON_B64", "")
	if _, err := NewFCMPusher(context.Background()); !errors.Is(err, firebaseapp.ErrNotConfigured) {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
}
