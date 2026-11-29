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
//	notify <action>              Send notifications (digest, bookmarks, daily)
//	healthcheck                  One-shot probe of the running API /health
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"confnotifier/internal/api"
	"confnotifier/internal/config"
	"confnotifier/internal/discovery"
	"confnotifier/internal/extract"
	"confnotifier/internal/notify"
	"confnotifier/internal/pipeline"
	"confnotifier/internal/store"
	"confnotifier/internal/verify"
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

// runHealthcheck is a one-shot liveness probe for the container HEALTHCHECK.
// It GETs the running API's /health endpoint once and exits 0 on HTTP 200,
// non-zero otherwise, so Docker reports the container healthy only while the
// API actually responds (it never starts a second server on the same port).
// The target is configurable via HEALTHCHECK_URL (default
// http://localhost:PORT/health, PORT defaulting to 8080).
func runHealthcheck() {
	url := healthcheckURL()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := probeHealth(ctx, url); err != nil {
		log.Fatalf("healthcheck: %v", err)
	}
	log.Printf("healthcheck: %s ok", url)
}

// healthcheckURL resolves the probe target, honoring HEALTHCHECK_URL and
// falling back to http://localhost:PORT/health (PORT default 8080).
func healthcheckURL() string {
	if url := os.Getenv("HEALTHCHECK_URL"); url != "" {
		return url
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return "http://localhost:" + port + "/health"
}

// probeHealth performs one GET against url and returns nil only on HTTP 200,
// so a non-zero exit (via runHealthcheck's log.Fatalf) marks the container
// unhealthy. It never starts a server.
func probeHealth(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("probe %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", url, resp.StatusCode)
	}
	return nil
}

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

// telegramNotifier adapts notify.HTTPTelegram to pipeline.Notifier.
type telegramNotifier struct{ t *notify.HTTPTelegram }

func (n telegramNotifier) Notify(ctx context.Context, conf map[string]any) (bool, error) {
	body := notify.BuildConferenceMessage(conf)
	if _, err := n.t.SendPlain(ctx, body); err != nil {
		return false, err
	}
	return true, nil
}

func (n telegramNotifier) SendPlain(ctx context.Context, text string) (int, error) {
	return n.t.SendPlain(ctx, text)
}

// leaseRefreshInterval is how often a running scrape refreshes its job lease.
// It is well under jobLeaseTTL (15m) so a long scrape never ages out its lease,
// yet frequent enough that a crashed instance's lease is reclaimed promptly.
const leaseRefreshInterval = 5 * time.Minute

// leaseHeartbeat refreshes the scrape job lease on a fixed cadence until the run
// ends (ctx cancelled or leaseStop closed), so a scrape that runs up to the
// two-hour job timeout never ages out its 15-minute lease and gets stolen by a
// second instance. A refresh is a no-op once the lease is released, so the
// goroutine is safe to outlive the release.
func leaseHeartbeat(ctx context.Context, p *store.Pool, jobName, owner string, stop <-chan struct{}) {
	ticker := time.NewTicker(leaseRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-ticker.C:
			if err := store.RefreshJobLease(ctx, p, jobName, owner); err != nil {
				log.Printf("refresh scrape job lease: %v", err)
			}
		}
	}
}

func runScrape() error {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p, err := store.NewPool(ctx)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}

	// Single-instance execution guard: only one scrape may hold the 'scrape'
	// job lease at a time. If another deployment or worker already holds it,
	// exit cleanly — cancel-in-progress is false, so we never run concurrently.
	// The lease is renewable: a heartbeat goroutine refreshes it on a cadence
	// well under the TTL so a scrape that runs up to the two-hour job timeout
	// never ages out and gets its lease stolen by a second instance.
	holder := store.JobHolderToken()
	acquired, err := store.AcquireJobLease(ctx, p, "scrape", holder)
	if err != nil {
		log.Fatalf("job lease: %v", err)
	}
	if !acquired {
		log.Println("another scrape run holds the 'scrape' lease — exiting")
		os.Exit(0)
	}
	leaseStop := make(chan struct{})
	defer func() {
		if err := store.ReleaseJobLease(ctx, p, "scrape", holder); err != nil {
			log.Printf("release scrape job lease: %v", err)
		}
	}()
	defer close(leaseStop)
	go leaseHeartbeat(ctx, p, "scrape", holder, leaseStop)

	client := extract.NewClient(extract.ClientConfig{
		BaseURL:  cfg.OpenAIBaseURL,
		APIKey:   cfg.OpenAIKey,
		RPM:      30,
		RPD:      1000,
		Timeout:  30 * time.Second,
		Attempts: 2,
	})
	log.Printf("extraction client: model=%s base=%s", extract.Model, cfg.OpenAIBaseURL)

	tg := notify.NewHTTPTelegram()
	extractor := extract.NewHTTPExtractor(client)
	disc := discovery.New(p, log.Default())
	runner := pipeline.NewRunner(p, client, disc, extractor, telegramNotifier{tg}, log.Default())
	runner.SetDryRun(hasDryRunFlag(os.Args))
	result := runner.Run(ctx)
	if result.Err != nil {
		// The run did not complete faithfully (a discovery/store failure). The
		// scraper_runs row already records status='failed'; surface it here too
		// without leaking the run lock (normal return runs the deferred release).
		log.Printf("scrape run did not complete faithfully: %v", result.Err)
		return result.Err
	}
	if result.Failed > 0 {
		log.Printf("scrape run complete: %d failed candidate(s) queued for retry", result.Failed)
	}
	return nil
}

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
		APIKey:   cfg.OpenAIKey,
		RPM:      30,
		RPD:      1000,
		Timeout:  30 * time.Second,
		Attempts: 2,
	})
	tg := notify.NewHTTPTelegram()
	extractor := extract.NewHTTPExtractor(client)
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
