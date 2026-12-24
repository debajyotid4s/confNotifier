// Deadline-change detection: diff a fresh extraction against stored values,
// guard against swaps/mislabels/backward moves, and compose the channel post.
package verify

import (
	"fmt"
	"strings"
	"time"

	"confnotifier/internal/conf"
	"confnotifier/internal/extract"
	"confnotifier/internal/store"
)

// buildChangeMessage composes the "deadline updated" channel post, rendering
// each move as "<s>old</s> → <b>new</b> 📝 <i>Updated</i>". Mirrors the
// Telegram strikethrough change alert.
func buildChangeMessage(title, website string, changes []deadlineChange) string {
	lines := make([]string, 0, len(changes))
	for _, c := range changes {
		lines = append(lines, fmt.Sprintf("<s>%s</s> → <b>%s</b> 📝 <i>Updated</i>", shortDate(c.old), shortDate(c.new)))
	}
	return fmt.Sprintf("📢 <b>Deadline Updated</b>\n\n<b>%s</b>\n\n%s\n\n🔗 <a href=\"%s\">%s</a>",
		title, strings.Join(lines, "\n"), website, website)
}

// shortDate renders a YYYY-MM-DD date as "Jan 02" for the channel post.
func shortDate(iso string) string {
	if t, err := time.Parse("2006-01-02", iso); err == nil {
		return t.Format("Jan 02")
	}
	return iso
}

// diffDeadlines compares a fresh extraction with stored values and returns the
// field updates to apply and the moves to announce. Mirrors
// scraper/verifier/diff._diff_deadlines.
func diffDeadlines(result extract.ExtractResult, stored map[string]any, website string) ([]deadlineUpdate, []deadlineChange) {
	swapped := swappedFields(result, stored)
	var updates []deadlineUpdate
	var changes []deadlineChange
	for _, typ := range conf.SubmissionTypes {
		if swapped[typ] {
			fmt.Printf("deadline_verification: %s — %s swapped, skipping\n", website, typ)
			continue
		}
		if ok, _ := conf.ValidateDeadlineContext(typ, ctxStr(result[typ+"_deadline_context"])); !ok {
			fmt.Printf("deadline_verification: %s — %s context mismatch, skipping\n", website, typ)
			continue
		}
		newDate := conf.CoerceDate(result[typ+"_deadline"])
		if newDate.IsZero() {
			continue
		}
		oldStr := stored[typ]
		var oldDate time.Time
		if s, ok := oldStr.(string); ok && s != "" {
			if t, err := time.Parse("2006-01-02", s); err == nil {
				oldDate = t
			}
		}
		newISO := newDate.Format("2006-01-02")
		if oldDate.Format("2006-01-02") == newISO {
			continue
		}
		// Reject backward moves unless the stored value matches the other
		// field's freshly extracted date (a previously misplaced value).
		if !oldDate.IsZero() && newDate.Before(oldDate) && !acceptForwardSwap(result, typ, oldDate) {
			fmt.Printf("deadline_verification: %s — %s moved backward %s → %s, skipping\n",
				website, typ, oldDate.Format("2006-01-02"), newISO)
			continue
		}
		label, _ := result[typ+"_deadline_label"].(string)
		if label == "" {
			label = typ
		}
		updates = append(updates, deadlineUpdate{typ: typ, date: newISO, label: label})
		if !oldDate.IsZero() {
			changes = append(changes, deadlineChange{old: oldDate.Format("2006-01-02"), new: newISO, label: label})
		}
	}
	return updates, changes
}

// acceptForwardSwap reports whether a backward move corrects a misplaced value
// (the stored old date now matches the other field's extracted date).
func acceptForwardSwap(result extract.ExtractResult, typ string, oldDate time.Time) bool {
	for _, other := range conf.SubmissionTypes {
		if other == typ {
			continue
		}
		if conf.CoerceDate(result[other+"_deadline"]).Equal(oldDate) {
			return true
		}
	}
	return false
}

// swappedFields reports deadline types whose fresh value is another type's
// stored value (abstract<->full_paper reversed). Those are not real moves and
// must not be applied. Mirrors Python _check_deadline_swap in the verifier.
func swappedFields(result extract.ExtractResult, stored map[string]any) map[string]bool {
	newVals := map[string]time.Time{}
	storedVals := map[string]time.Time{}
	for _, typ := range conf.SubmissionTypes {
		newVals[typ] = conf.CoerceDate(result[typ+"_deadline"])
		if s, ok := stored[typ].(string); ok && s != "" {
			if t, err := time.Parse("2006-01-02", s); err == nil {
				storedVals[typ] = t
			}
		}
	}
	out := map[string]bool{}
	for _, t := range conf.CheckDeadlineSwap(newVals, storedVals) {
		out[t] = true
	}
	return out
}

// ctxStr returns a string field, or "" when absent/non-string.
func ctxStr(v any) string {
	s, _ := v.(string)
	return s
}

// deadlinesLost reports a page that used to expose deadlines but now returns
// none: usually the site was restructured, or extraction is being blocked, and
// silently treating that as "no change" would hide it forever. Returns the
// number of deadlines the DB held.
func deadlinesLost(stored map[string]any, result extract.ExtractResult) (bool, int) {
	had := 0
	for _, typ := range conf.DeadlineTypes {
		if s, ok := stored[typ].(string); ok && s != "" {
			had++
		}
	}
	if had == 0 {
		return false, 0
	}
	for _, typ := range conf.DeadlineTypes {
		if !conf.CoerceDate(result[typ+"_deadline"]).IsZero() {
			return false, had
		}
	}
	return true, had
}

// storedMap renders a verification row's deadlines as {type: date-string}.
func storedMap(row store.VerificationRow) map[string]any {
	out := map[string]any{}
	if row.AbstractDL != nil {
		out["abstract"] = *row.AbstractDL
	}
	if row.FullPAPERDL != nil {
		out["full_paper"] = *row.FullPAPERDL
	}
	return out
}
