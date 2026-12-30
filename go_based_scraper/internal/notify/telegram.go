package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// SendTimeout bounds a single Telegram API call, matching notifier.config.
const sendTimeout = 15 * time.Second

// HTTPTelegram is the production Telegram, talking to api.telegram.org.
type HTTPTelegram struct {
	botToken string
	channel  string
	baseURL  string
	client   *http.Client
}

// NewHTTPTelegram builds a Telegram from the process environment, or says which
// setting is missing.
func NewHTTPTelegram() (*HTTPTelegram, error) {
	t := &HTTPTelegram{
		botToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		channel:  resolveChannel(os.Getenv("TELEGRAM_CHANNEL_ID"), os.Getenv("TELEGRAM_CHANNEL_LINK")),
		baseURL:  "https://api.telegram.org",
		client:   &http.Client{Timeout: sendTimeout},
	}
	if t.botToken == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN not set")
	}
	if t.channel == "" {
		return nil, fmt.Errorf("TELEGRAM_CHANNEL_ID or TELEGRAM_CHANNEL_LINK not set")
	}
	return t, nil
}

// NewTestHTTPTelegram builds a Telegram pointed at baseURL (for tests).
func NewTestHTTPTelegram(baseURL, token, channel string) *HTTPTelegram {
	return &HTTPTelegram{
		botToken: token,
		channel:  channel,
		baseURL:  strings.TrimRight(baseURL, "/"),
		client:   &http.Client{Timeout: sendTimeout},
	}
}

func resolveChannel(a, b string) string {
	if strings.Contains(a, "t.me/") {
		return "@" + strings.Trim(strings.SplitN(a, "t.me/", 2)[1], "/")
	}
	if a != "" {
		return a
	}
	return b
}

// TelegramURL returns the API endpoint for a method, for testability.
func (t *HTTPTelegram) telegramURL(method string) string {
	return fmt.Sprintf("%s/bot%s/%s", t.baseURL, t.botToken, method)
}

func (t *HTTPTelegram) Post(ctx context.Context, method string, payload map[string]any) (map[string]any, error) {
	if t.botToken == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN not set")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.telegramURL(method), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram %s: %d: %s", method, resp.StatusCode,
			strings.TrimSpace(string(data)[:min(300, len(data))]))
	}
	var out struct {
		OK     bool           `json:"ok"`
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// SendPlain posts an HTML message to the channel, returning the message id or 0.
func (t *HTTPTelegram) SendPlain(ctx context.Context, text string) (int, error) {
	if t.channel == "" {
		return 0, fmt.Errorf("TELEGRAM_CHANNEL_ID or TELEGRAM_CHANNEL_LINK not set")
	}
	result, err := t.Post(ctx, "sendMessage", map[string]any{
		"chat_id":                  t.channel,
		"text":                     text,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	})
	if err != nil || result == nil {
		return 0, err
	}
	id, _ := result["message_id"].(float64)
	return int(id), nil
}
