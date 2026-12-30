// Push helpers: the device list and alert copy (digest copy lives in
// notify_digest.go).
package api

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"confnotifier/internal/store"
)

// allDeviceTokens returns every registered FCM token.
func allDeviceTokens(ctx context.Context, db store.DB) ([]string, error) {
	rows, err := db.Query(ctx, "SELECT fcm_token FROM device_tokens")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Alert is one pending push for one user.
type Alert struct {
	ConferenceID int
	Title        string
	DeadlineType string
	Reason       string
	DeadlineDate time.Time
}

// alertBody builds the notification copy and payload for one user's pending
// alerts.
func alertBody(alerts []Alert) (string, map[string]string) {
	if len(alerts) == 1 {
		a := alerts[0]
		kind := strings.ReplaceAll(a.DeadlineType, "_", " ")
		var body string
		switch a.Reason {
		case "changed":
			body = "Deadline updated for " + a.Title
		case "urgent_24h":
			body = "⏰ Deadline tomorrow — " + a.Title + " — submit now"
		default:
			days := daysUntil(a.DeadlineDate)
			switch {
			case days <= 0:
				body = "Today — " + a.Title + " deadline"
			case days == 1:
				body = "Tomorrow — " + a.Title + " — " + kind
			default:
				body = fmt.Sprintf("%s — %s due in %dd", a.Title, kind, days)
			}
		}
		return body, map[string]string{
			"type":          "deadline_change",
			"conference_id": strconv.Itoa(a.ConferenceID),
			"screen":        "calendar",
		}
	}

	urgent := []Alert{}
	for _, a := range alerts {
		if a.Reason == "urgent_24h" {
			urgent = append(urgent, a)
		}
	}
	var body string
	if len(urgent) > 0 {
		names := alertNames(urgent[:min(len(urgent), 3)])
		body = fmt.Sprintf("⏰ %d deadline(s) tomorrow — %s", len(urgent), names)
	} else {
		names := alertNames(alerts[:min(len(alerts), 3)])
		if len(alerts) > 3 {
			names += " +" + strconv.Itoa(len(alerts)-3)
		}
		body = "Deadlines approaching: " + names
	}
	return body, map[string]string{"type": "deadline_change", "screen": "upcoming"}
}

// alertNames joins up to three titles with commas.
func alertNames(head []Alert) string {
	names := make([]string, 0, len(head))
	for _, a := range head {
		names = append(names, a.Title)
	}
	return strings.Join(names, ", ")
}

// daysUntil returns whole days from today (UTC) to d.
func daysUntil(d time.Time) int {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	return int(d.Truncate(24*time.Hour).Sub(today) / (24 * time.Hour))
}
