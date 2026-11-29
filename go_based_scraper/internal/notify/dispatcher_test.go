package notify

import (
	"context"
	"errors"
	"testing"

	"confnotifier/internal/store"
)

// sptr returns a pointer to s.
func sptr(s string) *string { return &s }

// fakePusher is an in-memory Pusher. dead tokens are reported permanently
// invalid; failTopic / failMulti force a transient total failure.
type fakePusher struct {
	multicasts int
	topics     int
	dead       map[string]bool
	silence    map[string]bool
	failTopic  bool
	failMulti  bool
}

func (f *fakePusher) Multicast(_ context.Context, batches []PushBatch) ([]PushResult, error) {
	f.multicasts++
	if f.failMulti {
		return nil, errors.New("fcm total failure")
	}
	results := make([]PushResult, 0, len(batches))
	for _, b := range batches {
		var dead []string
		sent := 0
		for _, tok := range b.Tokens {
			switch {
			case f.dead != nil && f.dead[tok]:
				dead = append(dead, tok)
			case f.silence != nil && f.silence[tok]:
				// neither sent nor dead: an ambiguous FCM outcome
			default:
				sent++
			}
		}
		results = append(results, PushResult{Sent: sent, Dead: dead})
	}
	return results, nil
}

func (f *fakePusher) Topic(_ context.Context, topic, title, body string, data map[string]string) error {
	f.topics++
	if f.failTopic {
		return errors.New("fcm topic failure")
	}
	return nil
}

// TestDeliverTopicDelivered: a topic row that the pusher accepts is delivered.
func TestDeliverTopicDelivered(t *testing.T) {
	f := &fakePusher{}
	d := &Dispatcher{pusher: f}
	if got := d.deliver(context.Background(), &store.OutboxRow{Topic: sptr("all_users"), Body: "hi"}); got != outcomeDelivered {
		t.Fatalf("deliver topic = %v, want delivered", got)
	}
	if f.topics != 1 {
		t.Errorf("topics = %d, want 1", f.topics)
	}
}

// TestDeliverTopicTransient: a topic push error is transient (retryable).
func TestDeliverTopicTransient(t *testing.T) {
	f := &fakePusher{failTopic: true}
	d := &Dispatcher{pusher: f}
	if got := d.deliver(context.Background(), &store.OutboxRow{Topic: sptr("all_users"), Body: "hi"}); got != outcomeTransient {
		t.Fatalf("deliver topic = %v, want transient", got)
	}
}

// TestDeliverTargetedDelivered: a targeted push whose token is accepted is delivered.
func TestDeliverTargetedDelivered(t *testing.T) {
	f := &fakePusher{}
	d := &Dispatcher{pusher: f}
	row := &store.OutboxRow{DeviceToken: sptr("tok-1"), Body: "hi"}
	if got := d.deliver(context.Background(), row); got != outcomeDelivered {
		t.Fatalf("deliver targeted = %v, want delivered", got)
	}
	if f.multicasts != 1 {
		t.Errorf("multicasts = %d, want 1", f.multicasts)
	}
}

// TestDeliverTargetedPermanent: a token FCM reports dead is a permanent failure.
func TestDeliverTargetedPermanent(t *testing.T) {
	f := &fakePusher{dead: map[string]bool{"tok-bad": true}}
	d := &Dispatcher{pusher: f}
	row := &store.OutboxRow{DeviceToken: sptr("tok-bad"), Body: "hi"}
	if got := d.deliver(context.Background(), row); got != outcomePermanent {
		t.Fatalf("deliver dead token = %v, want permanent", got)
	}
}

// TestDeliverTargetedTotalErrorTransient: a total send error (no per-token
// result) is transient, so the row is retried rather than dead-lettered.
func TestDeliverTargetedTotalErrorTransient(t *testing.T) {
	f := &fakePusher{failMulti: true}
	d := &Dispatcher{pusher: f}
	row := &store.OutboxRow{DeviceToken: sptr("tok-1"), Body: "hi"}
	if got := d.deliver(context.Background(), row); got != outcomeTransient {
		t.Fatalf("deliver total-error = %v, want transient", got)
	}
}

// TestDeliverTargetedAmbiguousTransient: sent 0 and not dead is ambiguous;
// retry rather than discard the push.
func TestDeliverTargetedAmbiguousTransient(t *testing.T) {
	f := &fakePusher{silence: map[string]bool{"tok-x": true}} // sends nothing, deads nothing
	d := &Dispatcher{pusher: f}
	row := &store.OutboxRow{DeviceToken: sptr("tok-x"), Body: "hi"}
	if got := d.deliver(context.Background(), row); got != outcomeTransient {
		t.Fatalf("deliver ambiguous = %v, want transient", got)
	}
}

// TestDeliverTitleDefaults: an unset title falls back to the app name.
func TestDeliverTitleDefaults(t *testing.T) {
	if got := titleOf(&store.OutboxRow{}); got != "Call4Paper" {
		t.Errorf("titleOf(nil) = %q, want Call4Paper", got)
	}
	if got := titleOf(&store.OutboxRow{Title: sptr("Conf")}); got != "Conf" {
		t.Errorf("titleOf = %q, want Conf", got)
	}
}

// TestDecodeData: data JSON round-trips; missing/malformed yields empty.
func TestDecodeData(t *testing.T) {
	if got := decodeData(nil); len(got) != 0 {
		t.Errorf("decodeData(nil) = %v, want empty", got)
	}
	if got := decodeData(sptr(`{"type":"urgent","screen":"calendar"}`)); got["type"] != "urgent" {
		t.Errorf("decodeData(json) = %v, want type=urgent", got)
	}
	if got := decodeData(sptr(`not json`)); len(got) != 0 {
		t.Errorf("decodeData(bad) = %v, want empty", got)
	}
}

// TestContains: membership check for the dead-token test.
func TestContains(t *testing.T) {
	if tokenInList([]string{"a", "b"}, "b") != true {
		t.Error("contains should find b")
	}
	if tokenInList([]string{"a", "b"}, "c") != false {
		t.Error("contains should miss c")
	}
}
