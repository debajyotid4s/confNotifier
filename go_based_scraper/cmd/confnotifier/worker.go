package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"confnotifier/internal/config"
	"confnotifier/internal/notify"
	"confnotifier/internal/store"
)

// notifyWorkerPoll is how often the outbox is checked for due notifications.
const notifyWorkerPoll = 5 * time.Second

// runNotifyWorker delivers the app's push notifications: the API queues them in
// the outbox, and this process sends each due row through FCM until it is
// stopped (SIGINT or SIGTERM). Only one worker delivers at a time.
func runNotifyWorker(ctx context.Context) error {
	if err := config.Require("DATABASE_URL"); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	p, err := store.NewPool(ctx)
	if err != nil {
		return err
	}
	pusher, err := notify.NewFCMPusher()
	if err != nil {
		return err
	}
	if pusher == nil {
		return errors.New("no Firebase service account is set")
	}
	err = withLease(ctx, p, "notify_worker", func(ctx context.Context) error {
		d := notify.NewDispatcher(p, pusher, notifyWorkerPoll, nil, log.Default())
		// Deliveries a crashed worker left half done.
		if n, err := d.Reconcile(ctx); err != nil {
			log.Printf("reconcile stale deliveries: %v", err)
		} else if n > 0 {
			log.Printf("reconciled %d stuck delivery(ies)", n)
		}
		log.Println("notify_worker: started")
		return d.Run(ctx)
	})
	if errors.Is(err, errBusy) {
		log.Println("another notify_worker is running, nothing to do")
		return nil
	}
	if ctx.Err() != nil {
		log.Println("notify_worker: stopped")
		return nil
	}
	return err
}
