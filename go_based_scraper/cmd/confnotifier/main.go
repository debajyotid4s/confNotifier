// ConfNotifier: conference scraper, deadline verifier, Telegram digest and API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"

	"confnotifier/internal/api"
	"confnotifier/internal/config"
	"confnotifier/internal/store"
)

const usage = `Usage: confnotifier <command>

Commands:
  scrape [--dry-run]   Find and save new conferences (dry run: writes nothing, no AI calls)
  verify               Recheck saved conferences and post changed deadlines
  remind               Post the daily "UPCOMING DEADLINES" digest to Telegram
  api                  Start the HTTP API server
  notify-worker        Deliver the app's queued push notifications
  healthcheck          Probe the running API once
`

func main() {
	// Local convenience; deployments set real environment variables.
	loadDotEnv()

	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	ctx := context.Background()
	var err error
	switch command {
	case "scrape":
		err = runScrape(ctx, slices.Contains(os.Args[2:], "--dry-run"))
	case "verify":
		err = runVerify(ctx)
	case "remind":
		err = runRemind(ctx)
	case "api":
		err = runAPI(ctx)
	case "notify-worker":
		err = runNotifyWorker(ctx)
	case "healthcheck":
		err = runHealthcheck(ctx)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(1)
	}
	if err != nil {
		log.Fatalf("%s: %v", command, err)
	}
}

func runAPI(ctx context.Context) error {
	if err := config.Require("DATABASE_URL", "JWT_SECRET", "NOTIFY_SECRET", "PORT"); err != nil {
		return err
	}
	p, err := store.NewPool(ctx)
	if err != nil {
		return err
	}
	log.Printf("API starting on :%s", os.Getenv("PORT"))
	defer p.Close()
	server := api.NewServer(p)
	defer startPushWorker(ctx, p, server.PushQueued())()
	return server.Start()
}

// errBusy means another instance is already running the job.
var errBusy = errors.New("another instance is running")

// withLease runs job while holding its single-instance lease in the database,
// refreshed until the job ends so that a long run never loses it.
func withLease(ctx context.Context, p *store.Pool, name string, job func(context.Context) error) error {
	holder := store.JobHolderToken()
	acquired, err := store.AcquireJobLease(ctx, p, name, holder)
	if err != nil {
		return err
	}
	if !acquired {
		return errBusy
	}
	defer func() {
		if err := store.ReleaseJobLease(context.WithoutCancel(ctx), p, name, holder); err != nil {
			log.Printf("%v", err)
		}
	}()
	refreshCtx, stop := context.WithCancel(ctx)
	defer stop()
	go refreshLease(refreshCtx, p, name, holder)
	return job(ctx)
}
