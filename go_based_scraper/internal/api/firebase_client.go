// Shared Firebase app bootstrap for the Firebase Admin Go SDK.
//
// Both ID-token verification (firebase.go) and FCM delivery (fcm.go) start from
// one lazily-initialized *firebase.App, so the service account is read once and
// the SDK's internal key/credential caches are shared. A missing or malformed
// service account yields errFirebaseUnconfigured so callers can distinguish
// "unavailable" (503) from "invalid" (401).
package api

import (
	"context"
	"net/http"
	"strings"
	"sync"

	firebase "firebase.google.com/go"
	"google.golang.org/api/option"
)

// errFirebaseUnconfigured reports Firebase is not configured.
var errFirebaseUnconfigured = &apiError{http.StatusServiceUnavailable, "Firebase not configured"}

var (
	firebaseAppMu  sync.Mutex
	firebaseApp    *firebase.App
	firebaseAppErr error
)

// newFirebaseApp returns a laz-initialized Firebase app from the configured
// service account, cached for the process lifetime.
func newFirebaseApp() (*firebase.App, error) {
	firebaseAppMu.Lock()
	defer firebaseAppMu.Unlock()
	if firebaseApp != nil {
		return firebaseApp, firebaseAppErr
	}
	raw := firebaseServiceAccountJSON()
	if raw == "" {
		firebaseAppErr = errFirebaseUnconfigured
		return nil, firebaseAppErr
	}
	app, err := firebase.NewApp(context.Background(), nil, option.WithCredentialsJSON([]byte(raw)))
	if err != nil {
		firebaseAppErr = &apiError{http.StatusServiceUnavailable, "Firebase init failed: " + err.Error()}
		return nil, firebaseAppErr
	}
	firebaseApp = app
	return app, nil
}

// firebaseServiceAccountJSON returns the raw service-account JSON from env or the
// mounted secret path, transparently base64-decoding a base64-encoded value.
func firebaseServiceAccountJSON() string {
	raw := getenvDefault("FIREBASE_SERVICE_ACCOUNT_JSON", getenvDefault("FIREBASE_SERVICE_ACCOUNT_JSON_B64", ""))
	if raw == "" {
		if b, err := readFile("/etc/secrets/firebase.json"); err == nil {
			raw = string(b)
		}
	}
	if raw != "" && !strings.HasPrefix(raw, "{") {
		if dec, err := base64URLDecode(raw); err == nil && strings.HasPrefix(string(dec), "{") {
			raw = string(dec)
		}
	}
	return raw
}
