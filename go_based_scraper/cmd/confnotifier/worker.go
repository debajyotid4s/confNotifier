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
	"confnotifier/internal/firebaseapp"
	"confnotifier/internal/notify"
	"confnotifier/internal/store"
)

const (
	// pushPoll is how often the outbox is checked for due notifications.
	pushPoll = 5 * time.Second
	// workerRetry is how long to wait for the lease of another worker, or after a
	// failure: during a deploy the old instance still holds it for a moment.
	workerRetry = 30 * time.Second
)

// runNotifyWorker delivers the app's push notifications as its own process, until
// it is stopped (SIGINT or SIGTERM). render.yaml runs the same worker inside the
// API instead (PUSH_WORKER=on), which needs no second service.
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
	defer p.Close()
	return deliverPushes(ctx, p, nil)
}

// deliverPushes sends what the API queues in the outbox through FCM until ctx ends.
// With queued it works at the start and after each signal, and leaves the database
// alone in between; without, it looks for work every pushPoll. Only one worker
// delivers at a time, whatever the number of processes; the others wait to take over.
func deliverPushes(ctx context.Context, p *store.Pool, queued <-chan struct{}) error {
	pusher, err := notify.NewFCMPusher(ctx)
	if err != nil {
		return err
	}
	d := notify.NewDispatcher(p, pusher, pushPoll, nil, log.Default())
	deliver := d.Run
	if queued != nil {
		deliver = d.Drain
	}
	log.Println("push worker: started")
	for ctx.Err() == nil {
		err := withLease(ctx, p, "notify_worker", deliver)
		if err == nil { // the outbox is empty
			select {
			case <-ctx.Done():
			case <-queued:
			}
			continue
		}
		if ctx.Err() == nil && !errors.Is(err, errBusy) {
			log.Printf("push worker: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(workerRetry):
		}
	}
	log.Println("push worker: stopped")
	return nil
}

// startPushWorker runs deliverPushes beside the API when PUSH_WORKER is "on"; queued
// signals new pushes. The returned function stops it and waits until a push being
// sent is finished. The API serves on without Firebase: pushes then wait in the outbox.
func startPushWorker(ctx context.Context, p *store.Pool, queued <-chan struct{}) (stop func()) {
	if os.Getenv("PUSH_WORKER") != "on" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := deliverPushes(ctx, p, queued); errors.Is(err, firebaseapp.ErrNotConfigured) {
			log.Println("push worker: off, FIREBASE_SERVICE_ACCOUNT_JSON is not set")
		} else if err != nil {
			log.Printf("push worker: %v", err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
