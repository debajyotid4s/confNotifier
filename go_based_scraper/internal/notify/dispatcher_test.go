package notify

import (
	"context"
	"errors"
	"log"
	"testing"

	"confnotifier/internal/store"
)

// sptr returns a pointer to s.
func sptr(s string) *string { return &s }

// fakePusher is an in-memory Pusher: tokens in dead are gone, and fail makes every
// send fail for now.
type fakePusher struct {
	sent []Push
	dead map[string]bool
	fail bool
}

func (f *fakePusher) Send(_ context.Context, p Push) error {
	f.sent = append(f.sent, p)
	switch {
	case f.fail:
		return errors.New("fcm is down")
	case f.dead[p.Token]:
		return ErrDeadToken
	}
	return nil
}

// TestDeliver: who a row is sent to, and how each result is classified.
func TestDeliver(t *testing.T) {
	topic := &store.OutboxRow{Topic: sptr("all_users"), Title: sptr("T"), Body: "hi", Data: sptr(`{"type":"reminder"}`)}
	device := &store.OutboxRow{DeviceToken: sptr("tok"), Body: "hi"}
	for name, c := range map[string]struct {
		row    *store.OutboxRow
		pusher *fakePusher
		want   string
	}{
		"topic":          {topic, &fakePusher{}, store.AttemptSuccess},
		"device":         {device, &fakePusher{}, store.AttemptSuccess},
		"topic fails":    {topic, &fakePusher{fail: true}, store.AttemptTemporaryFailure},
		"device fails":   {device, &fakePusher{fail: true}, store.AttemptTemporaryFailure},
		"device is gone": {device, &fakePusher{dead: map[string]bool{"tok": true}}, store.AttemptPermanentFailure},
	} {
		d := &Dispatcher{pusher: c.pusher, logger: log.Default()}
		got := d.deliver(context.Background(), c.row)
		if got.Status != c.want || (got.Error == "") != (c.want == store.AttemptSuccess) {
			t.Errorf("%s = %+v, want %s", name, got, c.want)
		}
		sent := c.pusher.sent[0]
		if c.row == topic && (sent.Topic != "all_users" || sent.Token != "" || sent.Title != "T" || sent.Data["type"] != "reminder") {
			t.Errorf("%s sent %+v", name, sent)
		}
		if c.row == device && (sent.Token != "tok" || sent.Topic != "" || sent.Title != "Call4Paper") {
			t.Errorf("%s sent %+v", name, sent)
		}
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
