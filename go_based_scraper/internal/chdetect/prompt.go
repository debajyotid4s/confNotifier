// Homepage-change triage: why a productive homepage went quiet.
//
// This is the LLM half of scraper/change_detector. The deterministic half
// (link-count history, median baseline, zero-streak flagging) lives in
// internal/discovery/detect.go; this package decides *why* a flagged domain
// stopped producing links and acts on the answer.
package chdetect

// Verdicts the model may return. Ported verbatim from
// scraper/change_detector/constants.py.
var Verdicts = map[string]bool{
	"redesigned":      true,
	"section_removed": true,
	"blocked":         true,
	"down":            true,
	"no_new_edition":  true,
}

const (
	// ClassifyIntervalHours throttles triage per domain: a page that is simply
	// between editions should not be re-asked every run.
	ClassifyIntervalHours = 24
	// AlertIntervalHours throttles the Telegram alert the same way.
	AlertIntervalHours = 24
	// MaxClassificationsPerRun caps the LLM spend, so a mass outage (every
	// domain unreachable at once) cannot eat the extraction budget.
	MaxClassificationsPerRun = 3
	// MaxVerdictTokens bounds the triage reply.
	MaxVerdictTokens = 400
	// maxPageTextChars is how much page text the model sees.
	maxPageTextChars = 4000
	// maxPrevLinks is how many historical links are shown as context.
	maxPrevLinks = 10
)

// VerdictSchema is the JSON schema sent to the model. It matches Python's
// VERDICT_SCHEMA exactly, including the required-keys list.
const VerdictSchema = `{
  "type": "object",
  "properties": {
    "verdict": {"type": "string", "enum": ["blocked", "down", "no_new_edition", "redesigned", "section_removed"]},
    "reason": {"type": "string"},
    "new_links": {
      "type": "array",
      "items": {"type": "string"},
      "description": "Only for 'redesigned': up to 5 conference-related URLs on the page"
    }
  },
  "required": ["verdict", "reason", "new_links"],
  "additionalProperties": false
}`

// VerdictPrompt is the system prompt. Ported verbatim from
// scraper/change_detector/constants.py::VERDICT_PROMPT so both runtimes ask
// the same question in the same words.
const VerdictPrompt = `You are a website change detector for a conference tracking bot.

A Bangladeshi university homepage previously contained links to academic conferences.
Today the bot found ZERO conference links on it. You are given the domain, the links it
historically produced, and the current page text.

Decide why. Reply with JSON only:
- verdict: one of
  - "redesigned"      — the page still announces conferences, but links moved to a
                         format the bot's pattern matcher could not catch
  - "section_removed" — conference announcements have been removed from the page
  - "blocked"         — the page is a bot challenge (e.g. Cloudflare), login wall,
                         or error page
  - "down"            — the page fails to load, is empty, or is temporarily unavailable
  - "no_new_edition"  — the page is fine and unchanged; there is simply no new
                         conference edition announced right now
- reason: one short sentence explaining the verdict
- new_links: if verdict is "redesigned", list up to 5 conference-related URLs you can
  see in the page text; otherwise an empty array`

// Verdict is one domain's triage answer.
type Verdict struct {
	Verdict  string   `json:"verdict"`
	Reason   string   `json:"reason"`
	NewLinks []string `json:"new_links"`
}
