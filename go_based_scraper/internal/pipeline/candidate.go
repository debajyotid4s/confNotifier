package pipeline

import (
	"context"
	"log"
	"time"

	"confnotifier/internal/conf"
	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// Extractor fetches a URL's text and turns it into a normalised extraction.
// The production implementation uses the browser/fetch tiers + LLM; tests use
// a fake.
type Extractor interface {
	Extract(ctx context.Context, url string) (string, error)
	ExtractConferences(ctx context.Context, pageText, sourceURL string, previousDeadlines map[string]any, now time.Time, client *extract.Client) (extract.ExtractResult, error)
	DailyExhausted() bool
}

// Store is the subset of the data layer the processor depends on. The concrete
// *store.Pool satisfies it; tests supply a fake so the processor can be
// exercised without a database.
type Store interface {
	SaveConference(ctx context.Context, result map[string]any, existingID int) (*store.SaveConferenceResult, error)
	StoredSubmissionDeadlines(ctx context.Context, website string, existingID int) (map[string]any, error)
	IncrementRetry(ctx context.Context, url string) error
}

// CandidateProcessor runs one candidate through precheck -> extract ->
// validate -> save, returning the outcome (scraper/pipeline/runner/
// candidate.py::_process_candidate).
type CandidateProcessor struct {
	store     Store
	index     *store.ConferenceIndex
	terminal  map[string]bool
	retryable map[string]bool
	client    *extract.Client
	extract   Extractor
	nowf      func() time.Time
	stats     *RunStats
	logger    *log.Logger
	dryRun    bool
	filtered  map[string]int // precheck rejections, by reason
}

// SetDryRun toggles dry-run mode. When true, no DB writes (SaveConference,
// IncrementRetry) happen; the processor still runs discovery/extraction/validation and reports what it
// *would* save, so a dry run validates the pipeline without touching prod.
func (cp *CandidateProcessor) SetDryRun(v bool) { cp.dryRun = v }

// NewCandidateProcessor builds a processor. now defaults to time.Now.
func NewCandidateProcessor(st Store, index *store.ConferenceIndex, terminal []string,
	retryable []string, client *extract.Client, ext Extractor, stats *RunStats, logger *log.Logger) *CandidateProcessor {
	term := make(map[string]bool, len(terminal))
	for _, u := range terminal {
		term[conf.CanonicalURL(u)] = true
	}
	var retry map[string]bool
	if retryable != nil {
		retry = make(map[string]bool, len(retryable))
		for _, u := range retryable {
			retry[u] = true
		}
	}
	if logger == nil {
		logger = log.Default()
	}
	return &CandidateProcessor{
		store: st, index: index, terminal: term, retryable: retry, client: client,
		extract: ext, stats: stats, logger: logger,
		filtered: map[string]int{},
	}
}

// AlreadyVisited reports whether an earlier run decided this link, conference or
// not. Such a link is never opened as new again, however it is spelled (http or
// https, www., trailing slash, tracking parameters).
func (cp *CandidateProcessor) AlreadyVisited(raw string) bool {
	return cp.terminal[conf.CanonicalURL(raw)]
}

func (cp *CandidateProcessor) now() time.Time {
	if cp.nowf != nil {
		return cp.nowf()
	}
	return time.Now().UTC()
}

// Process runs one candidate and returns its outcome.
func (cp *CandidateProcessor) Process(ctx context.Context, raw string) (string, Outcome) {
	// Retryable URLs count one more attempt. This happens before the precheck,
	// matching Python's _process_candidate, so a retry that is later rejected
	// still burns its attempt.
	if cp.retryable != nil {
		if _, retrying := cp.retryable[raw]; retrying {
			if cp.dryRun {
				cp.stats.Bump("retry")
			} else {
				_ = cp.store.IncrementRetry(ctx, raw)
			}
		}
	}
	if cp.AlreadyVisited(raw) {
		cp.reject("already_visited")
		return raw, AlreadyDecided
	}
	// A root_year:{year}:{url} candidate is one edition of an address reused
	// every year. It resolves to its real URL and skips the precheck and the
	// website dedup, as in Python: an older edition saved under the same
	// website must not hide the new one.
	url, rootYear := conf.ParseRootYearTag(raw)
	if rootYear == 0 {
		if outcome, rejected := cp.precheck(url); rejected {
			return url, outcome
		}
	}

	// Dry-run stops short of the model. The plan's contract for --dry-run is
	// "discovery, precheck, fetch, text focus; no DB writes, no Telegram, no
	// Gemini", so the page is still fetched and focused, then reported.
	if cp.dryRun {
		return cp.dryRunCandidate(ctx, url)
	}

	cp.logger.Printf("Extracting data from: %s", url)
	result, err := cp.doExtract(ctx, url)
	if err != nil || result == nil {
		if cp.extract.DailyExhausted() {
			cp.stats.MarkQuotaExhausted()
		}
		if err != nil {
			cp.logger.Printf("Extraction failed for %s: %v", url, err)
		} else {
			cp.logger.Printf("Extraction failed for %s: empty response", url)
		}
		return url, FailedExtraction
	}
	if isConf, ok := result["is_conference"].(bool); !ok || !isConf {
		cp.logger.Printf("Not a conference: %s", url)
		return url, NotConference
	}
	confidence, _ := result["confidence"].(float64)
	if confidence < conf.MinConfidence {
		cp.logger.Printf("Low confidence %.2f for %s", confidence, url)
		return url, LowConfidence
	}
	if conf.IsConferenceInPast(result, cp.now()) {
		cp.logger.Printf("Conference already past: %s", url)
		return url, PastConference
	}
	// Dedup by website and edition / identity.
	reported := asString(result["website"])
	title, start := asString(result["title"]), asString(result["date_start"])
	deadlines := deadlineValues(conf.ExtractedDeadlines(result))
	if rootYear == 0 && cp.index.HasEdition(title, start, reported, deadlines) {
		cp.logger.Printf("Duplicate conference (this edition is saved under its website): %s", url)
		return url, DuplicateURL
	}
	existingID := cp.index.FindByIdentityArgs(title, start, reported, deadlines)
	// Stored deadlines for validation.
	stored := cp.storedDeadlines(ctx, reported, existingID)
	verdict := conf.ValidateExtraction(result, stored, cp.now())
	// A conference found after its deadline but before it starts is still
	// saved: extensions are common, and only a saved conference gets
	// the recheck. (MediCon 2027 was found six days late and lost for good.)
	foundLate := verdict.Reason == conf.ReasonDeadlinesPast &&
		conf.CoerceDate(result["date_start"]).After(cp.now())
	if !verdict.Ok && !foundLate {
		if verdict.Permanent {
			cp.logger.Printf("%s at %s — not retrying", verdict.Reason, url)
			return url, InvalidPermanent
		}
		cp.logger.Printf("%s at %s — retry next run", verdict.Reason, url)
		return url, FailedValidation
	}
	return cp.save(ctx, url, result, existingID)
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// deadlineValues converts parsed deadline dates to the loosely-typed slice the
// dedup index accepts, so indexing and lookup agree.
func deadlineValues(in []time.Time) []any {
	out := make([]any, len(in))
	for i, d := range in {
		out[i] = d
	}
	return out
}
