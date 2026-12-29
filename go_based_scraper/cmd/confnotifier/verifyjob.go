package main

import (
	"confnotifier/internal/extract"
	"confnotifier/internal/pipeline"
	"confnotifier/internal/store"
	"confnotifier/internal/verify"
	"context"
	"log"
	"time"
)

// runDeadlineVerification is the guarded deadline-verification step shared by
// `confnotifier verify` and the tail of `confnotifier scrape`. Python runs
// verify_deadlines as the last step of its runner
// (scraper/pipeline/runner/runner.py), gated by an 8h interval check.
//
// The interval guard resolves lookup errors to "run": missing a verification
// is worse than doing one twice (Python _should_run_verification parity). The
// job lease makes the step single-instance; a crashed holder's lease
// auto-reclaims after the TTL. When another instance holds the lease the step
// is skipped (0, nil) — never a hard exit, because the scrape tail must keep
// its own deferred lease release alive.
func runDeadlineVerification(
	ctx context.Context,
	p *store.Pool,
	ext *pipeline.ProbeExtractor,
	client *extract.Client,
	nf verify.Notifier,
) (int, error) {
	if last, lerr := store.GetTaskLastRun(ctx, p, "deadline_verification"); lerr != nil {
		log.Printf("deadline_verification: last-run lookup failed (%v) — proceeding", lerr)
	} else if last != nil && time.Since(*last) < 8*time.Hour {
		log.Printf("deadline_verification: last ran %.1fh ago (< 8h) — skipping",
			time.Since(*last).Hours())
		return 0, nil
	}

	holder := store.JobHolderToken()
	acquired, err := store.AcquireJobLease(ctx, p, "deadline_verification", holder)
	if err != nil {
		return 0, err
	}
	if !acquired {
		log.Println("another deadline_verification run holds the lease — skipping")
		return 0, nil
	}
	defer func() {
		if err := store.ReleaseJobLease(ctx, p, "deadline_verification", holder); err != nil {
			log.Printf("release deadline_verification job lease: %v", err)
		}
	}()

	v := verify.New(p, ext.LiveOnly(), nf, client)
	return v.Run(ctx)
}
