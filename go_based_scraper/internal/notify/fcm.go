package notify

import "context"

// FCM accepts at most 500 tokens per multicast call.
const FCMBatch = 500

// PushBatch is one multicast send to a batch of device tokens.
type PushBatch struct {
	Tokens []string
	Title  string
	Body   string
	// Data is the FCM payload (type, screen, optional conference_id).
	Data map[string]string
}

// PushResult is the outcome of one multicast send.
type PushResult struct {
	Sent int
	Dead []string
}

// Pusher sends FCM pushes. Defined here so tests inject a fake and never touch
// Firebase. Implementations must shard tokens into batches of <= FCMBatch.
type Pusher interface {
	// Multicast sends one message per token across all batches (bounded
	// concurrency), returning per-batch sent counts and dead tokens.
	Multicast(ctx context.Context, batches []PushBatch) ([]PushResult, error)
	// Topic broadcasts one message to a subscribed-topic fanout.
	Topic(ctx context.Context, topic, title, body string, data map[string]string) error
}
