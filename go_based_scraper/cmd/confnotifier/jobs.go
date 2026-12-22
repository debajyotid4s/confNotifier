package main

import (
	"confnotifier/internal/config"
	"confnotifier/internal/discovery"
	"confnotifier/internal/extract"
	"confnotifier/internal/notify"
	"confnotifier/internal/pipeline"
	"confnotifier/internal/store"
	"confnotifier/internal/verify"
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func runVerify() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}

	// Interval guard: skip when the last run is younger than 8h (matches the
	// Python _should_run_verification gate). Lookup errors resolve to "run" —
	// missing a verification is worse than doing one twice.
	if last, lerr := store.GetTaskLastRun(ctx, p, "deadline_verification"); lerr != nil {
		log.Printf("deadline_verification: last-run lookup failed (%v) — proceeding", lerr)
	} else if last != nil && time.Since(*last) < 8*time.Hour {
		log.Printf("deadline_verification: last ran %.1fh ago (< 8h) — skipping", time.Since(*last).Hours())
		return
	}

	// Single-instance guard: only one deadline_verification run at a time. The
	// verifier is short, so no heartbeat is needed — the 15-minute lease covers
	// the run, and a crashed holder's lease auto-reclaims on the next run.
	holder := store.JobHolderToken()
	acquired, err := store.AcquireJobLease(ctx, p, "deadline_verification", holder)
	if err != nil {
		log.Fatalf("job lease: %v", err)
	}
	if !acquired {
		log.Println("another deadline_verification run holds the lease — exiting")
		os.Exit(0)
	}
	defer func() {
		if err := store.ReleaseJobLease(ctx, p, "deadline_verification", holder); err != nil {
			log.Printf("release deadline_verification job lease: %v", err)
		}
	}()

	client := extract.NewClient(extract.ClientConfig{
		BaseURL:  cfg.OpenAIBaseURL,
		APIKeys:  cfg.OpenAIKeys(),
		RPM:      30,
		RPD:      1000,
		TPM:      extract.DefaultTPM,
		Timeout:  30 * time.Second,
		Attempts: 2,
	})
	tg := notify.NewHTTPTelegram()
	// The verifier must see the same pages the scraper did: JS-rendered and
	// Cloudflare-protected conference sites, not just plain-HTML ones.
	extractor := pipeline.NewProbeExtractor(discovery.NewBrowserFetcher(""), client)
	v := verify.New(p, extractor, telegramNotifier{tg}, client)
	sent, err := v.Run(ctx)
	if err != nil {
		log.Fatalf("verify: %v", err)
	}
	log.Printf("deadline_verification: complete, %d change notification(s) sent", sent)
}

func runRemind() {
	// The daily digest needs only the database and a Telegram channel — no LLM,
	// JWT, or notify secrets. Fail fast (exit 1) if any is missing, matching the
	// Python send_reminders shim, which requires the same three variables.
	for _, key := range []string{"DATABASE_URL", "TELEGRAM_BOT_TOKEN"} {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			log.Fatalf("missing required env var: %s", key)
		}
	}
	if os.Getenv("TELEGRAM_CHANNEL_ID") == "" && os.Getenv("TELEGRAM_CHANNEL_LINK") == "" {
		log.Fatalf("missing TELEGRAM_CHANNEL_ID or TELEGRAM_CHANNEL_LINK")
	}
	ctx := context.Background()
	p, err := store.NewPool(ctx)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}
	sent, err := notify.SendReminders(ctx, p, notify.NewHTTPTelegram(), time.Now())
	if err != nil {
		log.Fatalf("remind: %v", err)
	}
	if sent == 0 {
		log.Println("no upcoming deadlines in the reminder window — skipping digest")
		return
	}
	kind := "ies"
	if sent == 1 {
		kind = "y"
	}
	log.Printf("remind: complete, digest sent for %d deadline entr%s", sent, kind)
}

// notifyWorkerPoll bounds how often the delivery worker drains the outbox: a
// shorter poll lowers delivery latency for a queued push but hits the DB more.
const notifyWorkerPoll = 5 * time.Second

// runNotifyWorker runs the durable notification delivery worker. Producers only
// enqueue rows in the outbox; this process claims each due row and sends it via
// FCM, recording the outcome (delivered, retried with backoff, or dead-lettered
// on a permanent failure). It holds a single-instance 'notify_worker' job lease
// so only one worker delivers at a time, reconciles rows a crashed worker left
// stuck in 'delivering', then pumps until interrupted by SIGINT/SIGTERM.
func runNotifyWorker() {
	if _, err := config.Load(); err != nil {
		log.Fatalf("config error: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	p, err := store.NewPool(ctx)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}

	pusher, err := notify.NewFCMPusher()
	if err != nil {
		log.Fatalf("fcm pusher: %v", err)
	}
	if pusher == nil {
		log.Fatal("fcm pusher not configured: set FIREBASE_SERVICE_ACCOUNT_JSON (the delivery worker must be able to send)")
	}

	// Single-instance guard: only one worker delivers at a time. A 15-minute
	// lease covers any crash window; no heartbeat is needed since the loop is
	// long-running and the process is kept alive by the supervisor.
	holder := store.JobHolderToken()
	acquired, err := store.AcquireJobLease(ctx, p, "notify_worker", holder)
	if err != nil {
		log.Fatalf("job lease: %v", err)
	}
	if !acquired {
		log.Println("another notify_worker holds the lease — exiting")
		os.Exit(0)
	}
	defer func() {
		if err := store.ReleaseJobLease(ctx, p, "notify_worker", holder); err != nil {
			log.Printf("release notify_worker lease: %v", err)
		}
	}()

	d := notify.NewDispatcher(p, pusher, notifyWorkerPoll, nil, log.Default())
	if n, rerr := d.Reconcile(ctx); rerr != nil {
		log.Printf("reconcile stale deliveries: %v", rerr)
	} else if n > 0 {
		log.Printf("reconciled %d stuck delivery(ies)", n)
	}

	log.Println("notify_worker: started")
	if err := d.Run(ctx); err != nil {
		log.Printf("notify_worker: %v", err)
	}
	log.Println("notify_worker: stopped")
}

// loadDotEnv reads ./config/.env and exports each key=value pair. It is a
// convenience for local runs; production deployments set real env vars.
func loadDotEnv() {
	for _, path := range []string{"config/.env", ".env"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range splitLines(string(data)) {
			line = trimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			for i := 0; i < len(line); i++ {
				if line[i] == '=' {
					key := trimSpace(line[:i])
					val := trimSpace(line[i+1:])
					val = stripQuotes(val)
					// .env is a local-dev convenience: it only supplies a default
					// for a variable that is not already set. Real environment
					// variables (docker run -e, CI, production secrets) always win,
					// so a committed placeholder can never override a real value.
					if os.Getenv(key) == "" {
						os.Setenv(key, val)
					}
					break
				}
			}
		}
	}
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, c := range s {
		if c == '\n' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(c)
		}
	}
	return append(out, cur)
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}

func stripQuotes(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// hasDryRunFlag reports whether --dry-run (or -n) was passed after the
// subcommand. When set the scrape runs discovery/extraction/validation but
// writes nothing and posts no Telegram messages.
func hasDryRunFlag(args []string) bool {
	for _, a := range args {
		if a == "--dry-run" || a == "-n" {
			return true
		}
	}
	return false
}
