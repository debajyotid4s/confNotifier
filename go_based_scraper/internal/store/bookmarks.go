// Bookmark and device token operations.
package store

import (
	"context"
	"errors"
)

// IsBookmarked reports whether the user bookmarked a conference.
func IsBookmarked(ctx context.Context, p *Pool, userID string, confID int) (bool, error) {
	var marked bool
	err := p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM bookmarks WHERE user_id = $1 AND conference_id = $2)",
		userID, confID).Scan(&marked)
	return marked, err
}

// AddBookmark creates a bookmark, and logs the deadlines the user sees now as already
// announced: only a date that is new after this gets an alert. Idempotent: a duplicate
// changes nothing.
func AddBookmark(ctx context.Context, p *Pool, userID string, confID int) error {
	_, err := p.Exec(ctx, `
		WITH added AS (
			INSERT INTO bookmarks (user_id, conference_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING RETURNING user_id, conference_id
		)
		INSERT INTO notification_log (user_id, conference_id, deadline_type, deadline_date, reason)
		SELECT a.user_id, c.id, d.type, d.day, 'changed'
		  FROM added a
		  JOIN conferences c ON c.id = a.conference_id
		  LEFT JOIN conference_deadlines cd_abs ON cd_abs.conference_id = c.id AND cd_abs.type = 'abstract'
		  LEFT JOIN conference_deadlines cd_full ON cd_full.conference_id = c.id AND cd_full.type = 'full_paper'
		 CROSS JOIN LATERAL (VALUES
		       ('abstract', COALESCE(cd_abs.deadline, c.abstract_deadline)),
		       ('full_paper', COALESCE(cd_full.deadline, c.full_paper_deadline))) AS d(type, day)
		 WHERE d.day IS NOT NULL
		ON CONFLICT DO NOTHING`,
		userID, confID)
	return err
}

// DeleteBookmark removes a bookmark.
func DeleteBookmark(ctx context.Context, p *Pool, userID string, confID int) error {
	_, err := p.Exec(ctx,
		"DELETE FROM bookmarks WHERE user_id = $1 AND conference_id = $2",
		userID, confID)
	return err
}

// ErrDeviceConflict is returned when an FCM token is already owned by another
// user, so a caller cannot steal someone else's registration.
var ErrDeviceConflict = errors.New("token already registered to another user")

// UpsertDeviceToken registers or refreshes an FCM token for the caller. A token that
// belongs to another user is never taken over: it is ErrDeviceConflict. One statement
// decides, so two users registering the same token at once cannot both succeed.
func UpsertDeviceToken(ctx context.Context, p *Pool, userID, fcmToken string) error {
	tag, err := p.Exec(ctx,
		"INSERT INTO device_tokens (user_id, fcm_token, updated_at) VALUES ($1, $2, now()) "+
			"ON CONFLICT (fcm_token) DO UPDATE SET updated_at = now() "+
			"WHERE device_tokens.user_id = EXCLUDED.user_id",
		userID, fcmToken)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrDeviceConflict
	}
	return err
}

// DeleteDeviceToken removes a caller's FCM token. It is scoped to the user so a
// token cannot be removed by anyone who merely learns its value.
func DeleteDeviceToken(ctx context.Context, p *Pool, userID, fcmToken string) error {
	_, err := p.Exec(ctx, "DELETE FROM device_tokens WHERE fcm_token = $1 AND user_id = $2", fcmToken, userID)
	return err
}
