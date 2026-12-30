// Bookmark alerts: per-user deadline pushes for bookmarked conferences.
package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"confnotifier/internal/store"
)

// bookmarkTarget is one alert for one device: a user with two devices and three
// alerts has six.
type bookmarkTarget struct {
	FCMToken string
	UserID   string
	Alert    Alert
}

// bookmarkTargetsSQL selects every (device, conference, deadline type) whose
// alert has not been sent. notification_log is joined on the full identity
// including deadline_date, so an extension from A to B produces a fresh alert
// instead of being deduped against A. 'approaching' may resend once a day for
// engagement; 'changed' and 'urgent_24h' are sent once each. A deadline that has
// passed is never announced, even when it moved.
const bookmarkTargetsSQL = `
	WITH candidate AS (
		SELECT dt.fcm_token, dt.user_id, c.id AS conference_id, COALESCE(c.title, '') AS title,
		       dl.dl_type, dl.deadline_date,
		       CASE
		         WHEN dl.previous_date IS NOT NULL
		          AND dl.previous_date IS DISTINCT FROM dl.deadline_date THEN 'changed'
		         WHEN dl.deadline_date = CURRENT_DATE + 1 THEN 'urgent_24h'
		         WHEN dl.deadline_date <= CURRENT_DATE + 7 THEN 'approaching'
		       END AS reason
		  FROM device_tokens dt
		  JOIN bookmarks b ON b.user_id = dt.user_id
		  JOIN conferences c ON c.id = b.conference_id` + deadlineJoins + `
		 CROSS JOIN LATERAL (
		      VALUES
		        ('abstract', ` + abstractDeadline + `,
		         COALESCE(cd_abs.deadline_previous, c.abstract_deadline_previous)),
		        ('full_paper', ` + fullPaperDeadline + `,
		         COALESCE(cd_full.deadline_previous, c.full_paper_deadline_previous))
		 ) AS dl(dl_type, deadline_date, previous_date)
		 WHERE dl.deadline_date >= CURRENT_DATE
	)
	SELECT candidate.fcm_token, candidate.user_id::text, candidate.conference_id,
	       candidate.title, candidate.dl_type, candidate.deadline_date, candidate.reason
	  FROM candidate
	  LEFT JOIN notification_log nl
	         ON nl.user_id = candidate.user_id
	        AND nl.conference_id = candidate.conference_id
	        AND nl.deadline_type = candidate.dl_type
	        AND nl.deadline_date = candidate.deadline_date
	        AND nl.reason = candidate.reason
	        AND (candidate.reason <> 'approaching'
	             OR nl.notified_at::date = CURRENT_DATE)
	 WHERE candidate.reason IS NOT NULL
	   AND nl.id IS NULL
	 ORDER BY candidate.deadline_date, candidate.conference_id, candidate.dl_type
`

func bookmarkTargets(ctx context.Context, db store.DB) ([]bookmarkTarget, error) {
	rows, err := db.Query(ctx, bookmarkTargetsSQL)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (bookmarkTarget, error) {
		var t bookmarkTarget
		err := row.Scan(&t.FCMToken, &t.UserID, &t.Alert.ConferenceID, &t.Alert.Title,
			&t.Alert.DeadlineType, &t.Alert.DeadlineDate, &t.Alert.Reason)
		return t, err
	})
}

// handleNotifyBookmarks queues deadline alerts for bookmarked conferences.
func (s *Server) handleNotifyBookmarks(w http.ResponseWriter, r *http.Request) {
	result, err := s.queueBookmarkAlerts(r.Context())
	if err != nil {
		writeDBError(w, "bookmark alerts", err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// queueBookmarkAlerts queues one push per device, carrying all of its user's
// alerts, and logs the alerts. It runs once a day; a day without alerts stays open.
func (s *Server) queueBookmarkAlerts(ctx context.Context) (map[string]any, error) {
	result := map[string]any{"ok": true, "targets": 0, "enqueued": 0, "logged": 0, "message": "Already sent today"}
	_, err := s.queueOnce(ctx, "push:bookmarks", startOfDay(), func(tx pgx.Tx) (bool, error) {
		targets, err := bookmarkTargets(ctx, tx)
		if err != nil {
			return false, err
		}
		if len(targets) == 0 {
			result["message"] = "No approaching or changed deadlines"
			return false, nil
		}
		pushes, alerts := groupBookmarkAlerts(targets)
		result = map[string]any{"ok": true, "targets": len(targets), "enqueued": len(pushes), "logged": len(alerts)}
		return true, store.EnqueuePushes(ctx, tx, pushes, alerts)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// groupBookmarkAlerts turns the per-alert targets into one push per device and
// one log entry per user and alert.
func groupBookmarkAlerts(targets []bookmarkTarget) ([]store.Push, []store.NotificationEntry) {
	type userAlert struct {
		userID string
		alert  Alert
	}
	alertsByUser := map[string][]Alert{}
	seen := map[userAlert]bool{}
	var entries []store.NotificationEntry
	for _, t := range targets {
		if key := (userAlert{t.UserID, t.Alert}); !seen[key] {
			seen[key] = true
			alertsByUser[t.UserID] = append(alertsByUser[t.UserID], t.Alert)
			entries = append(entries, store.NotificationEntry{
				UserID: t.UserID, ConferenceID: t.Alert.ConferenceID, DeadlineType: t.Alert.DeadlineType,
				DeadlineDate: t.Alert.DeadlineDate, Reason: t.Alert.Reason,
			})
		}
	}
	var pushes []store.Push
	queued := map[string]bool{}
	for _, t := range targets {
		if queued[t.FCMToken] {
			continue
		}
		queued[t.FCMToken] = true
		body, data := alertBody(alertsByUser[t.UserID])
		pushes = append(pushes, store.Push{
			Kind: "bookmarks", Title: pushTitle, Body: body, Data: pushData(data), DeviceToken: t.FCMToken,
		})
	}
	return pushes, entries
}
