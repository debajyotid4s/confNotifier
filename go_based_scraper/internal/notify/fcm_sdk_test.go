package notify

import (
	"context"
	"sync"
	"testing"

	"firebase.google.com/go/messaging"
)

// TestIsPermanentFCMError pins the permanent-vs-transient split: only
// UNREGISTERED prunes the token (it is gone). INVALID_ARGUMENT (bad payload) and
// SENDER_ID_MISMATCH (project/credential mismatch) are request/config problems,
// so they are transient (retry, keep the token); anything else (network error,
// timeout, nil) is treated as retryable.
func TestIsPermanentFCMError(t *testing.T) {
	permanent := []string{
		"http error status: 400; reason: app instance has been unregistered; code: registration-token-not-registered",
	}
	for _, s := range permanent {
		if !isPermanentFCMError(errorString(s)) {
			t.Errorf("want permanent for %q", s)
		}
	}
	transient := []string{
		"http error status: 500; reason: backend servers encountered an unknown internl error; code: internal-error",
		"http error status: 429; reason: messaging service quota exceeded; code: message-rate-exceeded",
		"http error status: 503; reason: backend servers are temporarily unavailable; code: server-unavailable",
		"http error status: 400; reason: request contains an invalid argument; code: invalid-argument",
		"http error status: 400; reason: sender id does not match registration token; code: mismatched-credential",
		"context deadline exceeded",
		"transport closed",
	}
	for _, s := range transient {
		if isPermanentFCMError(errorString(s)) {
			t.Errorf("want transient/retryable for %q", s)
		}
	}
	if isPermanentFCMError(nil) {
		t.Error("nil error must not be permanent")
	}
}

// errorString is a tiny error adapter so the classification test can pass a
// plain string without importing a real FCM error type.
type errorString string

func (e errorString) Error() string { return string(e) }

// TestNewFCMPusherUnconfigured proves no service account yields a clean no-op
// pusher (nil, nil), so the API treats "no FCM" as skip, not error.
func TestNewFCMPusherUnconfigured(t *testing.T) {
	t.Setenv("FIREBASE_SERVICE_ACCOUNT_JSON", "")
	t.Setenv("FIREBASE_SERVICE_ACCOUNT_JSON_B64", "")
	p, err := NewFCMPusher()
	if err != nil {
		t.Fatalf("NewFCMPusher: %v", err)
	}
	if p != nil {
		t.Fatal("unconfigured FCM should yield a nil pusher")
	}
}

// fakeSender records calls, caps observed concurrency, and returns a per-token
// error so tests can exercise the pool + classification without Firebase. When
// hook is set it is invoked instead of the default per-token lookup.
type fakeSender struct {
	mu       sync.Mutex
	calls    int
	inFlight int
	maxInflt int
	errByTok map[string]error
	hook     func(*messaging.Message) (string, error)
}

func (f *fakeSender) call(ctx context.Context, msg *messaging.Message) (string, error) {
	f.mu.Lock()
	f.calls++
	f.inFlight++
	if f.inFlight > f.maxInflt {
		f.maxInflt = f.inFlight
	}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.inFlight--
		f.mu.Unlock()
	}()
	if f.hook != nil {
		return f.hook(msg)
	}
	if err, ok := f.errByTok[msg.Token]; ok {
		return "", err
	}
	return "proj/" + msg.Token, nil
}

// TestFCMPusherSendsIndividuallyAndClassifies proves each token becomes its own
// send (never a tokens-array body), sent counts aggregate correctly, permanent
// failures are recorded as dead, and transient ones are not.
func TestFCMPusherSendsIndividuallyAndClassifies(t *testing.T) {
	fs := &fakeSender{errByTok: map[string]error{
		"dead1": errorString("reason: ... code: registration-token-not-registered"),
		"dead2": errorString("reason: ... code: registration-token-not-registered"),
		"busy":  errorString("reason: ... code: server-unavailable"),
	}}
	p := &fcmPusher{send: fs.call, concurrency: 4}

	batch := PushBatch{
		Tokens: []string{"ok1", "dead1", "ok2", "busy", "dead2"},
		Title:  "T",
		Body:   "B",
		Data:   map[string]string{"type": "reminder"},
	}
	results, err := p.Multicast(context.Background(), []PushBatch{batch})
	if err != nil {
		t.Fatalf("Multicast: %v", err)
	}
	if fs.calls != 5 {
		t.Errorf("want 5 individual sends, got %d", fs.calls)
	}
	if results[0].Sent != 2 {
		t.Errorf("want 2 sent, got %d", results[0].Sent)
	}
	dead := results[0].Dead
	if len(dead) != 2 {
		t.Fatalf("want 2 dead, got %d (%v)", len(dead), dead)
	}
	for _, d := range dead {
		if d == "busy" {
			t.Error("transient failure must not be recorded as dead")
		}
	}
}

// TestFCMPusherBoundedConcurrency proves the pool never runs more than
// concurrency sends at once, so a large fan-out cannot hammer FCM.
func TestFCMPusherBoundedConcurrency(t *testing.T) {
	fs := &fakeSender{errByTok: map[string]error{}}
	p := &fcmPusher{send: fs.call, concurrency: 4}

	tokens := make([]string, 0, 100)
	for i := 0; i < 100; i++ {
		tokens = append(tokens, "t"+string(rune('0'+i%10)))
	}
	results, err := p.Multicast(context.Background(), []PushBatch{{Tokens: tokens, Title: "T", Body: "B"}})
	if err != nil {
		t.Fatalf("Multicast: %v", err)
	}
	if results[0].Sent != 100 {
		t.Errorf("want 100 sent, got %d", results[0].Sent)
	}
	if fs.maxInflt > 4 {
		t.Errorf("observed concurrency %d exceeds cap 4", fs.maxInflt)
	}
}

// TestFCMPusherTopic proves a topic broadcast sends one topic-scoped message.
func TestFCMPusherTopic(t *testing.T) {
	var got *messaging.Message
	fs := &fakeSender{hook: func(m *messaging.Message) (string, error) {
		got = m
		return "proj/topic", nil
	}}
	p := &fcmPusher{send: fs.call, concurrency: 4}

	if err := p.Topic(context.Background(), "all_users", "Call4Paper", "body",
		map[string]string{"type": "reminder"}); err != nil {
		t.Fatalf("Topic: %v", err)
	}
	if got == nil || got.Topic != "all_users" || got.Notification == nil {
		t.Fatalf("topic message not sent correctly: %+v", got)
	}
	if got.Notification.Title != "Call4Paper" || got.Notification.Body != "body" {
		t.Errorf("topic notification = %+v", got.Notification)
	}
}
