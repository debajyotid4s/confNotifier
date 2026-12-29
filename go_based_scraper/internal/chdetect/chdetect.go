// Homepage-change triage runner.
package chdetect

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"sort"
	"strings"
	"time"

	"confnotifier/internal/store"
)

// Triager asks the model why a domain went quiet. The production
// implementation wraps extract.Client; tests supply a fake.
type Triager interface {
	Complete(ctx context.Context, systemPrompt, userContent, schemaJSON string) (map[string]any, error)
}

// Sender posts a plain Telegram message.
type Sender interface {
	SendPlain(ctx context.Context, text string) (int, error)
}

// Observed is what discovery saw for one domain this run.
type Observed struct {
	Found    int
	PageText string
}

// Run triages the domains discovery flagged.
//
// flagged maps domain to its baseline link count. It records the verdict for
// each triaged domain, re-queues any links the model recovered, re-baselines a
// domain that is merely between editions, and alerts once for a confirmed
// structure change. Mirrors scraper/change_detector/runner.py::run_detection_batch.
func Run(ctx context.Context, p *store.Pool, flagged map[string]int,
	observed map[string]Observed, t Triager, sender Sender, now time.Time, logger *log.Logger) {

	if logger == nil {
		logger = log.Default()
	}
	if len(flagged) == 0 || p == nil || t == nil {
		return
	}
	domains := make([]string, 0, len(flagged))
	for d := range flagged {
		domains = append(domains, d)
	}
	due, err := ClassificationDue(ctx, p, domains, now)
	if err != nil {
		logger.Printf("change_detector: classification due check: %v", err)
		return
	}
	ordered := make([]string, 0, len(domains))
	var skipped int
	for _, d := range domains {
		if due[d] {
			ordered = append(ordered, d)
		} else {
			skipped++
		}
	}
	if skipped > 0 {
		logger.Printf("change_detector: %d flagged domain(s) triaged <%dh ago — skipping",
			skipped, ClassifyIntervalHours)
	}
	// Highest baseline first: the busiest page going quiet matters most.
	sort.SliceStable(ordered, func(i, j int) bool {
		return flagged[ordered[i]] > flagged[ordered[j]]
	})

	for i, domain := range ordered {
		if i >= MaxClassificationsPerRun {
			logger.Printf("change_detector: capped triage at %d call(s); %d domain(s) deferred",
				MaxClassificationsPerRun, len(ordered)-MaxClassificationsPerRun)
			break
		}
		triageOne(ctx, p, domain, flagged[domain], observed[domain], t, sender, now, logger)
	}
}

// triageOne classifies one domain and acts on the verdict.
func triageOne(ctx context.Context, p *store.Pool, domain string, baseline int,
	obs Observed, t Triager, sender Sender, now time.Time, logger *log.Logger) {

	verdict, err := classify(ctx, t, domain, obs.PageText, PrevLinks(ctx, p, domain, maxPrevLinks))
	if err != nil || verdict == nil {
		logger.Printf("change_detector: classification failed for %s — retry in %dh",
			domain, ClassifyIntervalHours)
		_ = MarkClassified(ctx, p, domain, Verdict{Verdict: "unknown", Reason: "classification failed"})
		return
	}
	logger.Printf("change_detector: %s — verdict %s: %s", domain, verdict.Verdict, verdict.Reason)
	if err := MarkClassified(ctx, p, domain, *verdict); err != nil {
		logger.Printf("change_detector: mark classified %s: %v", domain, err)
	}
	if recovered := recoverLinks(ctx, p, verdict.NewLinks); recovered > 0 {
		logger.Printf("change_detector: re-discovered %d link(s) from %s", recovered, domain)
	}
	switch verdict.Verdict {
	case "no_new_edition":
		if err := ResetBaseline(ctx, p, domain); err == nil {
			logger.Printf("change_detector: %s — no new edition, re-baselined", domain)
		}
	case "blocked", "down":
		logger.Printf("change_detector: %s — %s (no alert, retry next run)", domain, verdict.Verdict)
	default:
		alertIfDue(ctx, p, domain, baseline, *verdict, sender, now, logger)
	}
}

// recoverLinks re-queues model-recovered URLs as pending, skipping anything
// that is not a safe http(s) URL (Python filters with is_safe_url).
func recoverLinks(ctx context.Context, p *store.Pool, links []string) int {
	var rows []store.SeenLink
	for _, u := range links {
		if !isSafeURL(u) {
			continue
		}
		rows = append(rows, store.SeenLink{URL: u, Source: "change_detector", Status: "pending"})
	}
	if len(rows) == 0 {
		return 0
	}
	n, err := store.SaveSeenLinksBulk(ctx, p, rows)
	if err != nil {
		return 0
	}
	return n
}

// isSafeURL accepts only absolute http(s) URLs with a host, so a recovered link
// can never be used to reach an internal service.
func isSafeURL(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// classify asks the model and validates its answer against Verdicts.
func classify(ctx context.Context, t Triager, domain, pageText string, prev []string) (*Verdict, error) {
	var sb strings.Builder
	sb.WriteString("Domain: " + domain + "\n\nPreviously discovered conference links:\n")
	if len(prev) == 0 {
		sb.WriteString("  (none)\n")
	} else {
		for _, u := range prev {
			sb.WriteString("  - " + u + "\n")
		}
	}
	sb.WriteString("\nCurrent page text:\n")
	if len(pageText) > maxPageTextChars {
		pageText = pageText[:maxPageTextChars]
	}
	sb.WriteString(pageText)

	raw, err := t.Complete(ctx, VerdictPrompt, sb.String(), VerdictSchema)
	if err != nil {
		return nil, err
	}
	name, _ := raw["verdict"].(string)
	if !Verdicts[name] {
		return nil, fmt.Errorf("unexpected classification %q", raw["verdict"])
	}
	v := &Verdict{Verdict: name}
	if r, ok := raw["reason"].(string); ok {
		v.Reason = r
	}
	if list, ok := raw["new_links"].([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok {
				v.NewLinks = append(v.NewLinks, s)
			}
		}
	}
	return v, nil
}
