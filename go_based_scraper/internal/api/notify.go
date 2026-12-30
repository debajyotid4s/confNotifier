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

// Alert is a deadline one user has not been told about yet.
type Alert struct {
	ConferenceID int
	Title        string
	DeadlineType string
	DeadlineDate time.Time
}

// alertBody builds the notification copy and payload for one user's alerts.
func alertBody(alerts []Alert) (string, map[string]string) {
	if len(alerts) == 1 {
		a := alerts[0]
		return fmt.Sprintf("%s: %s deadline is now %s", a.Title, strings.ReplaceAll(a.DeadlineType, "_", " "), a.DeadlineDate.Format("2 Jan 2006")),
			map[string]string{
				"type":          "deadline_change",
				"conference_id": strconv.Itoa(a.ConferenceID),
				"screen":        "calendar",
			}
	}
	var names []string
	for _, a := range alerts[:min(len(alerts), 3)] {
		names = append(names, a.Title)
	}
	body := "New deadlines: " + strings.Join(names, ", ")
	if len(alerts) > 3 {
		body += " +" + strconv.Itoa(len(alerts)-3)
	}
	return body, map[string]string{"type": "deadline_change", "screen": "upcoming"}
}
