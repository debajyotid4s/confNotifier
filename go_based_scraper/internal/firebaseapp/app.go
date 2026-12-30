// Package firebaseapp opens the project's Firebase app. The API (sign-in) and the
// push worker (FCM) both start from it, so the service account is read in one place.
package firebaseapp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	firebase "firebase.google.com/go/v4"
	"google.golang.org/api/option"
)

// ErrNotConfigured means no service account is set.
var ErrNotConfigured = errors.New("no Firebase service account is set")

// New opens the Firebase app of the configured service account.
func New(ctx context.Context) (*firebase.App, error) {
	account := serviceAccount()
	if account == "" {
		return nil, ErrNotConfigured
	}
	app, err := firebase.NewApp(ctx, nil, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(account)))
	if err != nil {
		return nil, fmt.Errorf("firebase: %w", err)
	}
	return app, nil
}

// serviceAccount returns the service account JSON: FIREBASE_SERVICE_ACCOUNT_JSON
// (plain or base64), else Render's secret file.
func serviceAccount() string {
	raw := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON")
	if raw == "" {
		raw = os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON_B64")
	}
	if raw == "" {
		file, _ := os.ReadFile("/etc/secrets/firebase.json")
		raw = string(file)
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "{") {
		return raw
	}
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawURLEncoding} {
		if plain, err := encoding.DecodeString(raw); err == nil {
			return string(plain)
		}
	}
	return raw // not base64 either: opening the app reports it
}
