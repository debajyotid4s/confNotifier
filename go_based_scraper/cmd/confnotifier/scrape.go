package main

import (
	"confnotifier/internal/conf"
	"confnotifier/internal/config"
	"confnotifier/internal/discovery"
	"confnotifier/internal/extract"
	"confnotifier/internal/notify"
	"confnotifier/internal/pipeline"
	"confnotifier/internal/store"
	"context"
	"log"
	"os"
	"time"
)

// telegramNotifier adapts notify.HTTPTelegram to pipeline.Notifier.
type telegramNotifier struct{ t *notify.HTTPTelegram }

// Notify posts a new conference. Deadlines that have passed are never shown, and
// nothing is posted when none is open.
func (n telegramNotifier) Notify(ctx context.Context, c map[string]any) (bool, error) {
	c, open := conf.OpenDeadlinesOnly(c, time.Now())
	if !open {
		return false, nil
	}
	body := notify.BuildConferenceMessage(c)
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

	dryRun := hasDryRunFlag(os.Args)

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
	//
	// Skipped entirely in dry-run: the lease lives in the job_leases table, and
	// a dry run must write nothing at all. Concurrency is still safe — GitHub's
	// workflow concurrency group serialises Go scrape runs — and a dry run
	// writes no data that could conflict with a concurrent production run.
	if !dryRun {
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
	} else {
		log.Println("dry-run: skipping job lease (no DB writes in this mode)")
	}

	client := extract.NewClient(extract.ClientConfig{
		BaseURL:  cfg.OpenAIBaseURL,
		APIKeys:  cfg.OpenAIKeys(),
		RPM:      30,
		RPD:      1000,
		TPM:      extract.DefaultTPM,
		Timeout:  30 * time.Second,
		Attempts: 2,
	})
	log.Printf("extraction client: model=%s base=%s keys=%d per-key limits: %drpm %drpd %dtpm",
		extract.Model, cfg.OpenAIBaseURL, len(cfg.OpenAIKeys()), 30, 1000, extract.DefaultTPM)

	tg := notify.NewHTTPTelegram()
	// Extraction uses the same transport escalation as discovery (insecure-TLS
	// HTTP tiers, then headless Chrome for JS/Cloudflare pages) and shares the
	// LLM client so DailyExhausted reflects the real budget.
	extractor := pipeline.NewProbeExtractor(discovery.NewBrowserFetcher(""), client)
	disc := discovery.New(p, log.Default())
	// Homepage-change triage: when a productive homepage goes quiet, ask the
	// model why. Shares the extraction client, so triage spend counts against
	// the same daily budget as extraction (and MaxClassificationsPerRun caps
	// how much of it one run can use).
	//
	// No sender: these are maintenance notes, and the Telegram channel is for
	// subscribers. Verdicts go to the run log and domain_stats only.
	disc.SetTriager(client, nil)
	runner := pipeline.NewRunner(p, client, disc, extractor, telegramNotifier{tg}, log.Default())
	runner.SetDryRun(dryRun)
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

	// Deadline verification is the guarded last step of a real scrape, exactly
	// as in the Python runner (scraper/pipeline/runner/runner.py: verify_deadlines
	// wrapped in try/except). A verification failure is logged, never fatal —
	// the scrape itself completed. Dry-run skips it: the verifier writes
	// deadline updates and can post Telegram change notifications.
	if !dryRun {
		if sent, verr := runDeadlineVerification(ctx, p, extractor, client, telegramNotifier{tg}); verr != nil {
			log.Printf("deadline_verification: uncaught error: %v", verr)
		} else if sent > 0 {
			log.Printf("deadline_verification: %d change notification(s) sent", sent)
		}
	}
	return nil
}
