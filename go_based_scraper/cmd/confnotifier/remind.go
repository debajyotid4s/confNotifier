package main

import (
	"context"
	"log"
	"time"

	"confnotifier/internal/config"
	"confnotifier/internal/notify"
	"confnotifier/internal/store"
)

// runRemind posts the daily digest: every submission deadline in the next 30
// days. It posts nothing when there is none.
func runRemind(ctx context.Context) error {
	if err := config.Require("DATABASE_URL"); err != nil {
		return err
	}
	tg, err := notify.NewHTTPTelegram()
	if err != nil {
		return err
	}
	p, err := store.NewPool(ctx)
	if err != nil {
		return err
	}
	sent, err := notify.SendReminders(ctx, p, tg, time.Now())
	if err != nil {
		return err
	}
	if sent == 0 {
		log.Println("remind: no deadline in the next 30 days, nothing posted")
		return nil
	}
	log.Printf("remind: digest posted with %d deadline(s)", sent)
	return nil
}
