package notify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSendPlainNoChannel(t *testing.T) {
	tg := NewTestHTTPTelegram("http://localhost", "tok", "")
	if _, err := tg.SendPlain(context.Background(), "hi"); err == nil {
		t.Error("expected error when channel unset")
	}
}

func TestHTTPPostSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, `{"ok":true,"result":{"message_id":42}}`)
	}))
	defer srv.Close()

	tg := NewTestHTTPTelegram(srv.URL, "tok", "@chan")
	result, err := tg.Post(context.Background(), "sendMessage", map[string]any{"chat_id": "@chan", "text": "hi"})
	if err != nil {
		t.Fatalf("Post error: %v", err)
	}
	if result["message_id"].(float64) != 42 {
		t.Errorf("expected 42, got %v", result["message_id"])
	}
}

func TestHTTPPostErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"ok":false,"description":"Bad Request"}`)
	}))
	defer srv.Close()

	tg := NewTestHTTPTelegram(srv.URL, "tok", "@chan")
	if _, err := tg.Post(context.Background(), "sendMessage", map[string]any{"text": "hi"}); err == nil {
		t.Error("expected error on non-200")
	}
}

func TestHTTPPostTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Hold the connection open past the client timeout.
		time.Sleep(2 * time.Second)
	}))
	defer srv.Close()

	tg := NewTestHTTPTelegram(srv.URL, "tok", "@chan")
	tg.client.Timeout = 50 * time.Millisecond
	if _, err := tg.Post(context.Background(), "sendMessage", map[string]any{"text": "hi"}); err == nil {
		t.Error("expected timeout error")
	}
}

func TestResolveChannel(t *testing.T) {
	cases := map[string]string{
		"@handle":             "@handle",
		"":                    "",
		"12345":               "12345",
		"https://t.me/mychan": "@mychan",
		"t.me/mychan":         "@mychan",
	}
	for in, want := range cases {
		if got := resolveChannel(in, ""); got != want {
			t.Errorf("resolveChannel(%q) = %q, want %q", in, got, want)
		}
	}
}
