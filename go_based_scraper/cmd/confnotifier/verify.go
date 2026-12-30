package main

import (
	"context"
	"errors"
	"log"

	"confnotifier/internal/config"
	"confnotifier/internal/notify"
	"confnotifier/internal/store"
	"confnotifier/internal/verify"
)

// runVerify reopens saved conferences, stores what changed and posts
// "Deadline Updated" for a moved deadline that is still open.
func runVerify(ctx context.Context) error {
	cfg, err := config.LoadScraper()
	if err != nil {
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
	err = withLease(ctx, p, "deadline_verification", func(ctx context.Context) error {
		extractor, client := newExtractor(cfg)
		sent, err := verify.New(p, extractor.LiveOnly(), tg, client).Run(ctx)
		if err == nil {
			log.Printf("verify: complete, %d deadline change(s) posted", sent)
		}
		return err
	})
	if errors.Is(err, errBusy) {
		log.Println("another verification is running, nothing to do")
		return nil
	}
	return err
}
