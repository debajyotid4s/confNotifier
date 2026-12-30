// Durable notification delivery worker.
//
// Producers (the API, scraper, verifier, reminders) never send FCM directly;
// they enqueue a row in the outbox. This worker claims the oldest due row,
// sends it via a Pusher, and records the outcome. status moves
// pending -> delivering -> delivered (success) | failed (dead-letter after
// max_attempts, or immediately on a permanent failure). A worker that crashes
// mid-delivery leaves a 'delivering' row; ReclaimStaleDeliveries, run every
// minute, returns it to 'pending'.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"confnotifier/internal/store"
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

// reclaimEvery is how often Run looks for deliveries that were claimed and never
// finished, because the worker or its database connection died.
const reclaimEvery = time.Minute

// Run delivers what is due, then checks again every poll, until ctx is done. A failed
// pump is logged and retried at the next poll (a transient DB error must not stop the
// loop).
func (d *Dispatcher) Run(ctx context.Context) error { return d.run(ctx, false) }

// Drain is Run until every queued push is sent or given up, retries included. A
// database that is asked nothing afterwards can go to sleep.
func (d *Dispatcher) Drain(ctx context.Context) error { return d.run(ctx, true) }

func (d *Dispatcher) run(ctx context.Context, untilEmpty bool) error {
	ticker := time.NewTicker(d.poll)
	defer ticker.Stop()
	var reclaimed time.Time
	for {
		if time.Since(reclaimed) >= reclaimEvery {
			reclaimed = time.Now()
			if n, err := d.Reconcile(ctx); err != nil {
				d.logger.Printf("reclaim stuck deliveries: %v", err)
			} else if n > 0 {
				d.logger.Printf("queued %d stuck delivery(ies) again", n)
			}
		}
		for ctx.Err() == nil {
			delivered, err := d.pump(ctx)
			if err != nil {
				d.logger.Printf("dispatch pump: %v", err)
			}
			if err != nil || !delivered {
				break
			}
		}
		if untilEmpty {
			if empty, err := store.OutboxEmpty(ctx, d.store); err != nil {
				d.logger.Printf("dispatch: %v", err)
			} else if empty {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// pump claims one due row and delivers it. It returns false when nothing was
// due. A claimed row is always finished, even when ctx ends meanwhile, so that a
// restart does not send it twice.
func (d *Dispatcher) pump(ctx context.Context) (bool, error) {
	row, err := store.ClaimOutbox(ctx, d.store, d.now())
	if err != nil || row == nil {
		return false, err
	}
	ctx = context.WithoutCancel(ctx)
	return true, store.FinishDelivery(ctx, d.store, row, d.deliver(ctx, row), d.now())
}

// Reconcile returns rows a crashed worker left stuck in 'delivering' to
// 'pending', so they are re-delivered. It returns the count reclaimed.
func (d *Dispatcher) Reconcile(ctx context.Context) (int, error) {
	return store.ReclaimStaleDeliveries(ctx, d.store, 30*time.Second)
}

// deliver sends one row and classifies the result. A dead token is permanent;
// anything else that went wrong is worth another try.
func (d *Dispatcher) deliver(ctx context.Context, row *store.OutboxRow) store.Delivery {
	msg := Push{Title: titleOf(row), Body: row.Body, Data: decodeData(row.Data)}
	if row.Topic != nil {
		msg.Topic = *row.Topic
	} else if row.DeviceToken != nil {
		msg.Token = *row.DeviceToken
	}
	err := d.pusher.Send(ctx, msg)
	switch {
	case err == nil:
		return store.Delivery{Status: store.AttemptSuccess}
	case errors.Is(err, ErrDeadToken):
		return store.Delivery{Status: store.AttemptPermanentFailure, Error: err.Error()}
	}
	d.logger.Printf("push %d, try %d: %v", row.ID, row.Attempts, err)
	return store.Delivery{Status: store.AttemptTemporaryFailure, Error: err.Error()}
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
