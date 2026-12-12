package extract

import (
	"net/http"
	"testing"
	"time"
)

func TestRetryAfterHeader(t *testing.T) {
	resp := &http.Response{Header: http.Header{"Retry-After": {"7"}}}
	if got := retryAfter(resp, nil); got != 7*time.Second {
		t.Fatalf("retryAfter = %s, want 7s", got)
	}
}

func TestRetryAfterBody(t *testing.T) {
	resp := &http.Response{Header: http.Header{}}
	body := []byte(`{"error":{"message":"Limit 8000 TPM. Please try again in 7.725s."}}`)
	if got := retryAfter(resp, body); got < 7*time.Second || got > 8*time.Second {
		t.Fatalf("retryAfter = %s, want ~7.7s", got)
	}
}

func TestRetryAfterMillisAndClamp(t *testing.T) {
	resp := &http.Response{Header: http.Header{"Retry-After": {"300"}}}
	if got := retryAfter(resp, nil); got != time.Minute {
		t.Fatalf("clamped retryAfter = %s, want 60s", got)
	}
	resp = &http.Response{Header: http.Header{}}
	if got := retryAfter(resp, []byte("try again in 250ms")); got != time.Second {
		t.Fatalf("ms retryAfter = %s, want 1s floor", got)
	}
}

func TestRetryAfterDefault(t *testing.T) {
	resp := &http.Response{Header: http.Header{}}
	if got := retryAfter(resp, []byte("429 rate limited")); got != 20*time.Second {
		t.Fatalf("retryAfter = %s, want 20s default", got)
	}
}
