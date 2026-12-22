// Package main provides usage help for the confnotifier CLI.
package main

import (
	"io"
	"os"
)

const usageText = `Usage: confnotifier <subcommand>

Subcommands:
  api                          Start the HTTP API server
  scrape [--dry-run]           Run the scraper pipeline (dry-run writes nothing)
  verify                       Run deadline verification only
  remind                       Send daily reminders
  notify-worker                Run the durable outbox delivery worker
  healthcheck                  One-shot probe of the running API's /health

Scheduled digests and bookmark alerts are served by the API's /internal/*
routes (X-Notify-Secret); there is no separate notify subcommand.`

func printUsage() {
	io.WriteString(os.Stderr, usageText+"\n")
}
