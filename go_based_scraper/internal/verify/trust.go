// Checks a re-extraction must pass before any of its dates is used: the same
// ones a new conference passes, plus one that it is still the stored edition.
package verify

import (
	"fmt"
	"time"

	"confnotifier/internal/conf"
	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// maxStartShift separates a postponed conference from its next edition. Yearly
// editions are about twelve months apart; AICBM 2026 was postponed by almost seven.
const maxStartShift = 300 * 24 * time.Hour

// untrusted returns why a re-extraction must be ignored, or "" when it may be
// used. When the page gives no conference date, the stored one judges its
// deadlines, so one after the conference is still dropped.
func untrusted(row store.VerificationRow, result extract.ExtractResult, now time.Time) string {
	if ok, _ := result["is_conference"].(bool); !ok {
		return "not a conference page"
	}
	if c, _ := result["confidence"].(float64); c < conf.MinConfidence {
		return fmt.Sprintf("low confidence %.2f", c)
	}
	if conf.IsConferenceInPast(result, now) {
		return "the page describes a past conference"
	}
	if row.DateStart == nil {
		return ""
	}
	stored, start := conf.CoerceDate(*row.DateStart), conf.CoerceDate(result["date_start"])
	if start.IsZero() {
		if result["date_end"] == nil {
			judged := map[string]any{"date_start": *row.DateStart}
			for _, typ := range conf.DeadlineTypes {
				judged[typ+"_deadline"] = result[typ+"_deadline"]
			}
			conf.SanitizeDates(judged, now)
			for _, typ := range conf.DeadlineTypes {
				result[typ+"_deadline"] = judged[typ+"_deadline"]
			}
		}
		return ""
	}
	if start.Sub(stored).Abs() > maxStartShift {
		return "another edition, starting " + start.Format("2006-01-02")
	}
	return ""
}
