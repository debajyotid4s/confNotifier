package main

import (
	"context"
	"errors"
	"log"
	"time"

	"confnotifier/internal/config"
	"confnotifier/internal/discovery"
	"confnotifier/internal/extract"
	"confnotifier/internal/pipeline"
	"confnotifier/internal/store"
)

// leaseRefresh is well under the lease's 15 minutes, so a long run keeps it and
// a crashed run frees it soon after.
const leaseRefresh = 5 * time.Minute

func refreshLease(ctx context.Context, p *store.Pool, name, holder string) {
	ticker := time.NewTicker(leaseRefresh)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := store.RefreshJobLease(ctx, p, name, holder); err != nil {
				log.Printf("%v", err)
			}
		}
	}
}

// newExtractor builds the page reader and the model client that scrape and
// verify share: plain HTTP first, then headless Chrome.
func newExtractor(cfg *config.Scraper) (*pipeline.ProbeExtractor, *extract.Client) {
	limits := extract.ClientConfig{
		BaseURL: cfg.OpenAIBaseURL, APIKeys: cfg.OpenAIKeys,
		RPM: 30, RPD: 1000, TPM: extract.DefaultTPM,
		Timeout: 30 * time.Second, Attempts: 2,
	}
	log.Printf("extraction client: model=%s base=%s keys=%d per-key limits: %drpm %drpd %dtpm",
		extract.Model, limits.BaseURL, len(limits.APIKeys), limits.RPM, limits.RPD, limits.TPM)
	client := extract.NewClient(limits)
	return pipeline.NewProbeExtractor(discovery.NewBrowserFetcher(""), client), client
}

// runScrape finds and saves new conferences. It never posts: the digest shows a
// new conference once its deadline is near.
func runScrape(ctx context.Context, dryRun bool) error {
	cfg, err := config.LoadScraper()
	if err != nil {
		return err
	}
	p, err := store.NewPool(ctx)
	if err != nil {
		return err
	}
	job := func(ctx context.Context) error {
		extractor, client := newExtractor(cfg)
		disc := discovery.New(p, log.Default())
		// When a productive homepage goes quiet, ask the model why.
		disc.SetTriager(client)
		runner := pipeline.NewRunner(p, client, disc, extractor, log.Default())
		runner.SetDryRun(dryRun)
		return runner.Run(ctx).Err
	}
	if dryRun {
		// The lease is a database row, and a dry run writes nothing.
		return job(ctx)
	}
	if err := withLease(ctx, p, "scrape", job); !errors.Is(err, errBusy) {
		return err
	}
	log.Println("another scrape is running, nothing to do")
	return nil
}
