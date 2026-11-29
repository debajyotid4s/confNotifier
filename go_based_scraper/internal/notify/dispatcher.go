// Durable notification delivery worker.
//
// Producers (the API, scraper, verifier, reminders) never send FCM directly;
// they enqueue a row in the outbox. This worker claims the oldest due row,
// sends it exactly once via a Pusher, and records the outcome. status moves
// pending -> delivering -> delivered (success) | failed (dead-letter after
// max_attempts, or immediately on a permanent failure). A worker that crashes
// mid-delivery leaves a 'delivering' row; ReclaimStaleDeliveries (or the
// startup reconcile) returns it to 'pending'.
package notify

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"confnotifier/internal/store"
)

// deliveryOutcome is the classified result of one send.
type deliveryOutcome int

const (
	outcomeDelivered deliveryOutcome = iota // FCM accepted the push.
	outcomeTransient                        // FCM or network hiccup: retry via outbox backoff.
	outcomePermanent                        // token gone / request malformed: dead-letter, no retry.
)

// Dispatcher delivers outbox rows. The store and now fields are injectable so
// the claim/deliver/record loop can be exercised against a real pool (integration)
// or a fake store (unit).
type Dispatcher struct {
	store  *store.Pool
	pusher Pusher
	now    func() time.Time
	poll   time.Duration
	logger *log.Logger
}

// NewDispatcher builds a worker over p that delivers via pusher. poll bounds how
// often it drains the outbox (a larger poll means higher latency for a queued
// push but fewer DB hits); now defaults to time.Now and logger to log.Default.
func NewDispatcher(p *store.Pool, pusher Pusher, poll time.Duration, now func() time.Time, logger *log.Logger) *Dispatcher {
	if poll <= 0 {
		poll = 5 * time.Second
	}
	if now == nil {
		now = time.Now
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Dispatcher{
		store:  p,
		pusher: pusher,
		now:    now,
		poll:   poll,
		logger: logger,
	}
}

// Run pumps the outbox once, then every poll, until ctx is done. A single failed
// pump is logged and skipped (a transient DB error must not stop the loop).
func (d *Dispatcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(d.poll)
	defer ticker.Stop()
	for {
		if err := d.pump(ctx); err != nil {
			d.logger.Printf("dispatch pump: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// pump claims one due row and delivers it. It returns nil when nothing was due.
func (d *Dispatcher) pump(ctx context.Context) error {
	row, err := store.ClaimOutbox(ctx, d.store, d.now())
	if err != nil {
		return err
	}
	if row == nil {
		return nil
	}
	d.finish(ctx, row, d.deliver(ctx, row))
	return nil
}

// Reconcile returns rows a crashed worker left stuck in 'delivering' to
// 'pending', so they are re-delivered. It returns the count reclaimed.
func (d *Dispatcher) Reconcile(ctx context.Context) (int, error) {
	return store.ReclaimStaleDeliveries(ctx, d.store, 30*time.Second)
}

// deliver sends one row and classifies the result. A topic row uses Topic; a
// targeted row uses a single-token Multicast. A dead token is permanent; a
// total send error or an ambiguous "not sent, not dead" is transient (retry).
func (d *Dispatcher) deliver(ctx context.Context, row *store.OutboxRow) deliveryOutcome {
	data := decodeData(row.Data)
	if row.Topic != nil && *row.Topic != "" {
		if err := d.pusher.Topic(ctx, *row.Topic, titleOf(row), row.Body, data); err != nil {
			return outcomeTransient
		}
		return outcomeDelivered
	}
	if row.DeviceToken == nil {
		// Malformed row (neither topic nor token): cannot deliver. Treat as
		// transient so the outbox audit records the attempt; it will dead-letter.
		return outcomeTransient
	}
	token := *row.DeviceToken
	results, err := d.pusher.Multicast(ctx, []PushBatch{{
		Tokens: []string{token},
		Title:  titleOf(row),
		Body:   row.Body,
		Data:   data,
	}})
	if err != nil {
		return outcomeTransient
	}
	if len(results) == 0 {
		return outcomeTransient
	}
	if results[0].Sent > 0 {
		return outcomeDelivered
	}
	if tokenInList(results[0].Dead, token) {
		return outcomePermanent
	}
	return outcomeTransient
}

// finish records the outcome and advances the row. On a permanent failure the
// dead token is pruned so it is not re-enqueued and re-failed later.
func (d *Dispatcher) finish(ctx context.Context, row *store.OutboxRow, o deliveryOutcome) {
	switch o {
	case outcomeDelivered:
		d.recordAttempt(ctx, row, store.AttemptSuccess, "fcm", "", "")
		if err := store.MarkOutboxDelivered(ctx, d.store, row.ID, "", d.now()); err != nil {
			d.logger.Printf("mark delivered %d: %v", row.ID, err)
		}
	case outcomePermanent:
		d.recordAttempt(ctx, row, store.AttemptPermanentFailure, "fcm", "", "permanent: token invalid")
		if err := store.MarkOutboxFailed(ctx, d.store, row.ID, "permanent: token invalid", d.now()); err != nil {
			d.logger.Printf("mark failed %d: %v", row.ID, err)
		}
		if row.DeviceToken != nil {
			if err := store.PruneDeadToken(ctx, d.store, *row.DeviceToken); err != nil {
				d.logger.Printf("prune dead token %q: %v", *row.DeviceToken, err)
			}
		}
	case outcomeTransient:
		if _, err := store.FailOutbox(ctx, d.store, row.ID, "fcm transient", d.now()); err != nil {
			d.logger.Printf("fail outbox %d: %v", row.ID, err)
		}
		d.recordAttempt(ctx, row, store.AttemptTemporaryFailure, "fcm", "", "fcm transient")
	}
}

// recordAttempt appends one delivery-attempt audit row.
func (d *Dispatcher) recordAttempt(ctx context.Context, row *store.OutboxRow, status, provider, msgID, errMsg string) {
	if err := store.RecordDeliveryAttempt(ctx, d.store, row.ID, row.Attempts, status, provider, msgID, errMsg); err != nil {
		d.logger.Printf("record attempt %d: %v", row.ID, err)
	}
}

// titleOf returns the row title, defaulting to the app name when unset.
func titleOf(row *store.OutboxRow) string {
	if row.Title != nil && *row.Title != "" {
		return *row.Title
	}
	return "Call4Paper"
}

// decodeData parses the outbox data JSON into a string map. A missing or
// malformed payload yields an empty map (most pushes carry no data).
func decodeData(data *string) map[string]string {
	if data == nil || *data == "" {
		return map[string]string{}
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(*data), &out); err != nil {
		return map[string]string{}
	}
	return out
}

// contains reports whether s is in list.
func tokenInList(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
