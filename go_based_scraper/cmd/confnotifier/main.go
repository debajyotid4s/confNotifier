// ConfNotifier — Go-based scraper and backend API.
//
// Usage:
//
//	confnotifier <subcommand> [arguments]
//
// Subcommands:
//
//	api                          Start the HTTP API server
//	scrape [--dry-run]           Run the scraper pipeline
//	verify                       Run deadline verification only
//	remind                       Send daily reminders
//	notify-worker                Run the durable outbox delivery worker
//	healthcheck                  One-shot probe of the running API /health
//
// Scheduled digests and bookmark alerts are served by the API's /internal/*
// routes (X-Notify-Secret), exactly as the Python scheduler drives them; there
// is no separate `notify` subcommand.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"confnotifier/internal/api"
	"confnotifier/internal/config"
	"confnotifier/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	// Load local .env if present (development convenience; not required in prod).
	loadDotEnv()

	switch os.Args[1] {
	case "healthcheck":
		runHealthcheck()
	case "api":
		runAPI()
	case "scrape":
		if err := runScrape(); err != nil {
			log.Printf("scrape: %v", err)
			os.Exit(1)
		}
	case "verify":
		runVerify()
	case "remind":
		runRemind()
	case "notify-worker":
		runNotifyWorker()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

// runAPI starts the HTTP API server. It is kept in main.go alongside the
// dispatch table so the CLI entry point stays in one place; the subcommand
// bodies live in healthcheck.go, scrape.go and jobs.go.
func runAPI() {
	cfg, err := config.LoadAPIConfig()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}
	log.Printf("API starting on :%s", cfg.Port)
	srv := api.NewServer(p)
	if err := srv.Start(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
