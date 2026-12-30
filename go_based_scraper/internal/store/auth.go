// Token revocation counters (API-owned; the scraper never touches users).
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ReadTokenVersion returns the user's current token version. A token's embedded
// `tv` must match this value or it is revoked.
func ReadTokenVersion(ctx context.Context, p *Pool, uid string) (int, error) {
	var tv int
	err := p.QueryRow(ctx,
		"SELECT token_version FROM users WHERE id = $1", uid).Scan(&tv)
	if err != nil {
		return 0, fmt.Errorf("read token version: %w", err)
	}
	return tv, nil
}

// SignOut revokes every token of a user and, in the same transaction, stops the
// pushes to the device that signed out. An app that does not name its device (""):
// all of the user's devices, since every one of them is now signed out.
func SignOut(ctx context.Context, p *Pool, uid, fcmToken string) error {
	return p.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE users SET token_version = token_version + 1 WHERE id = $1", uid); err != nil {
			return fmt.Errorf("sign out: %w", err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM device_tokens WHERE user_id = $1 AND ($2 = '' OR fcm_token = $2)", uid, fcmToken); err != nil {
			return fmt.Errorf("sign out device: %w", err)
		}
		return nil
	})
}

// DeleteAccount soft-deletes a user: bookmarks and devices go, the account is
// marked deleted, and every issued token is revoked, all in one transaction.
func DeleteAccount(ctx context.Context, p *Pool, uid string) error {
	return p.InTx(ctx, func(tx pgx.Tx) error {
		for _, sql := range []string{
			"DELETE FROM bookmarks WHERE user_id = $1",
			"DELETE FROM device_tokens WHERE user_id = $1",
			"UPDATE users SET deleted_at = now(), token_version = token_version + 1 WHERE id = $1",
		} {
			if _, err := tx.Exec(ctx, sql, uid); err != nil {
				return fmt.Errorf("delete account: %w", err)
			}
		}
		return nil
	})
}
