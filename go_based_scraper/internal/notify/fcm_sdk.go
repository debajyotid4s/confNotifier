// SDK-backed FCM push delivery, using the Firebase Admin Go SDK.
//
// The previous client spoke the FCM HTTP v1 API by hand and had three defects:
// it hit the wrong (legacy) endpoint, it posted a tokens-array body (invalid
// for v1, which requires exactly one token per message), and it never
// distinguished failures worth retrying from permanent ones. This pusher fixes
// all three: the SDK targets the correct v1 messages:send endpoint, each token
// becomes its own Message, sends run through a bounded worker pool, and each
// failure is classified permanent (prune the token) vs transient (retry).
package notify

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"sync"

	firebase "firebase.google.com/go"
	"firebase.google.com/go/messaging"
	"google.golang.org/api/option"
)

// fcmPushConcurrency caps how many FCM sends run at once per batch. It keeps a
// large fan-out from hammering FCM (and tripping quota) while still letting a
// single batch send in parallel.
const fcmPushConcurrency = 20

// permanentFCMErrors is the only FCM error code that prunes a token: UNREGISTERED
// means FCM has confirmed the token is gone, so it is never worth retrying.
//
// Everything else is a request or configuration problem, NOT a dead token, so it
// must be retried rather than pruned:
//   - INVALID_ARGUMENT  — a malformed message payload (bad data keys, too many
//     fields, etc.). The token may be perfectly valid.
//   - SENDER_ID_MISMATCH — a Firebase project/credential mismatch on the sender
//     side. The token is fine; the request is.
//
// Pruning on those two would delete valid registrations, so both are transient.
// See https://firebase.google.com/docs/fcm/http/v1#errorHandling.
//
// Matched against the SDK's normalized error text, which embeds these constants
// (e.g. "registration-token-not-registered" for UNREGISTERED).
var permanentFCMErrors = []string{
	"registration-token-not-registered", // UNREGISTERED
}

// fcmPusher is the SDK-backed Pusher. The send function is a field so tests can
// inject a fake and exercise the pool + classification without Firebase.
type fcmPusher struct {
	send        func(ctx context.Context, msg *messaging.Message) (string, error)
	concurrency int
}

// NewFCMPusher builds an SDK-backed FCM Pusher from the configured service
// account. It returns (nil, nil) when Firebase is unconfigured, so callers treat
// "no FCM" as a clean no-op rather than an error.
func NewFCMPusher() (Pusher, error) {
	raw := fcmServiceAccountJSON()
	if raw == "" {
		return nil, nil
	}
	app, err := firebase.NewApp(context.Background(), nil, option.WithCredentialsJSON([]byte(raw)))
	if err != nil {
		return nil, fmt.Errorf("fcm: init app: %w", err)
	}
	mc, err := app.Messaging(context.Background())
	if err != nil {
		return nil, fmt.Errorf("fcm: messaging client: %w", err)
	}
	return &fcmPusher{send: mc.Send, concurrency: fcmPushConcurrency}, nil
}

// Multicast sends one message per token across all batches, in parallel but
// bounded by fcmPushConcurrency. Each token is its own Message (never a
// tokens-array body). A permanent failure records the token as dead; a transient
// failure is left unrecorded so the caller's outbox can retry it.
func (f *fcmPusher) Multicast(ctx context.Context, batches []PushBatch) ([]PushResult, error) {
	results := make([]PushResult, len(batches))
	for i := range batches {
		results[i] = f.sendBatch(ctx, batches[i])
	}
	return results, nil
}

// sendBatch fans one batch of tokens out through a bounded pool.
func (f *fcmPusher) sendBatch(ctx context.Context, batch PushBatch) PushResult {
	res := PushResult{Dead: []string{}}
	if len(batch.Tokens) == 0 {
		return res
	}
	sem := make(chan struct{}, f.concurrency)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, token := range batch.Tokens {
		wg.Add(1)
		sem <- struct{}{}
		go func(token string) {
			defer wg.Done()
			defer func() { <-sem }()
			msg := &messaging.Message{
				Token:        token,
				Notification: &messaging.Notification{Title: batch.Title, Body: batch.Body},
				Data:         batch.Data,
			}
			if _, err := f.send(ctx, msg); err != nil {
				mu.Lock()
				defer mu.Unlock()
				if isPermanentFCMError(err) {
					res.Dead = append(res.Dead, token)
				}
				return
			}
			mu.Lock()
			defer mu.Unlock()
			res.Sent++
		}(token)
	}
	wg.Wait()
	return res
}

// Topic broadcasts one message to a subscribed-topic fanout.
func (f *fcmPusher) Topic(ctx context.Context, topic, title, body string, data map[string]string) error {
	msg := &messaging.Message{
		Topic:        topic,
		Notification: &messaging.Notification{Title: title, Body: body},
		Data:         data,
	}
	_, err := f.send(ctx, msg)
	return err
}

// fcmServiceAccountJSON returns the raw service-account JSON from env or the
// mounted secret path, transparently base64-decoding a base64-encoded value. It
// mirrors the api package's resolution so the two never drift.
func fcmServiceAccountJSON() string {
	raw := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON")
	if raw == "" {
		raw = os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON_B64")
	}
	if raw == "" {
		if b, err := os.ReadFile("/etc/secrets/firebase.json"); err == nil {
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

// base64URLDecode decodes a base64 value that may be URL-safe or standard. It
// mirrors the api package's base64URLDecode so the two service-account
// resolvers never drift.
func base64URLDecode(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// isPermanentFCMError reports whether an FCM send error is permanent (the token
// should be pruned) rather than transient (retry later). Any error whose text
// embeds a permanent code is permanent; everything else — transient FCM codes,
// network errors, timeouts — is treated as retryable.
func isPermanentFCMError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	for _, code := range permanentFCMErrors {
		if strings.Contains(s, code) {
			return true
		}
	}
	return false
}
