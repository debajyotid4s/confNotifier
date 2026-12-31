package notify

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"firebase.google.com/go/v4/messaging"

	"confnotifier/internal/firebaseapp"
)

// Push is one notification for one device (Token) or for every device subscribed
// to a topic (Topic).
type Push struct {
	Token string
	Topic string
	Title string
	Body  string
	// Data is what the app acts on (type, screen, optional conference_id).
	Data map[string]string
}

// ErrDeadToken means the app was uninstalled or the token replaced: the device can
// never be reached with it again.
var ErrDeadToken = errors.New("device no longer registered")

// Pusher sends FCM pushes. Defined here so tests inject a fake and never touch
// Firebase.
type Pusher interface {
	Send(ctx context.Context, p Push) error
}

// fcmTimeout bounds one FCM call, so a hanging one cannot stop the worker.
const fcmTimeout = 20 * time.Second

// pushTTL is how long FCM keeps a push for a phone that is offline. A reminder
// that is a day late is wrong.
const pushTTL = 12 * time.Hour

// fcmPusher sends through the Firebase Admin SDK (FCM HTTP v1).
type fcmPusher struct{ client *messaging.Client }

// NewFCMPusher opens FCM with the configured service account. Without one it
// returns firebaseapp.ErrNotConfigured.
func NewFCMPusher(ctx context.Context) (Pusher, error) {
	app, err := firebaseapp.New(ctx)
	if err != nil {
		return nil, err
	}
	client, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("fcm: %w", err)
	}
	return &fcmPusher{client}, nil
}

// Send delivers one push. Only "unregistered" is a dead token: a rejected payload
// or a wrong project says nothing about the device.
func (f *fcmPusher) Send(ctx context.Context, p Push) error {
	ctx, cancel := context.WithTimeout(ctx, fcmTimeout)
	defer cancel()
	_, err := f.client.Send(ctx, message(p))
	if messaging.IsUnregistered(err) {
		return ErrDeadToken
	}
	return err
}

// message is the FCM form of a push. The Android channel is the one the app
// creates for that kind of push; an alert about a deadline wakes the phone. The tag
// makes today's digest take the place of yesterday's.
func message(p Push) *messaging.Message {
	if p.Data["type"] == "update" {
		return updateMessage(p)
	}
	ttl := pushTTL
	android := messaging.AndroidNotification{ChannelID: "daily", Tag: "daily"}
	priority := "normal"
	if p.Data["type"] == "deadline_change" {
		android, priority = messaging.AndroidNotification{ChannelID: "bookmarks"}, "high"
	}
	return &messaging.Message{
		//lint:ignore SA1019 the app registers FCM tokens, not installation IDs
		Token:        p.Token,
		Topic:        p.Topic,
		Notification: &messaging.Notification{Title: p.Title, Body: p.Body},
		Data:         p.Data,
		Android: &messaging.AndroidConfig{
			Priority: priority, TTL: &ttl,
			Notification: &android,
		},
	}
}

// updateTTL is how long FCM keeps the news of a version for a phone that is offline:
// the four weeks it allows at most.
const updateTTL = 28 * 24 * time.Hour

// updateMessage is the push about a new version of the app. It has data only, so that
// the app itself shows it: only the app knows its version, and only it can make a tap
// open a web page. A phone that was offline gets the last one.
func updateMessage(p Push) *messaging.Message {
	ttl := updateTTL
	data := map[string]string{"title": p.Title, "body": p.Body}
	maps.Copy(data, p.Data)
	return &messaging.Message{
		//lint:ignore SA1019 the app registers FCM tokens, not installation IDs
		Token:   p.Token,
		Topic:   p.Topic,
		Data:    data,
		Android: &messaging.AndroidConfig{Priority: "high", TTL: &ttl, CollapseKey: "update"},
	}
}
