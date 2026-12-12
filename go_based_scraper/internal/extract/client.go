package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"confnotifier/internal/limiter"
)

// transientSignals are substrings that mark an error worth retrying on another
// attempt (mirrors scraper/extraction/client/gemini.py _is_transient).
var transientSignals = []string{
	"429", "503", "500", "rate", "unavailable", "overloaded", "timeout", "deadline exceeded",
}

func isTransient(err error) bool {
	s := strings.ToLower(err.Error())
	for _, sig := range transientSignals {
		if strings.Contains(s, sig) {
			return true
		}
	}
	return false
}

// Client is a single OpenAI-compatible endpoint + its rate limiter.
type Client struct {
	baseURL   string
	ring      *keyRing
	http      *http.Client
	limiter   *limiter.Limiter
	maxTokens int
	attempts  int
	// modelOverride, when non-empty, replaces the package Model const for this
	// client only — used to target a local server whose model id differs.
	modelOverride string
}

// ClientConfig configures a Client.
type ClientConfig struct {
	BaseURL       string
	APIKey        string
	APIKeys       []string // optional rotation pool; overrides APIKey when set
	RPM           int
	RPD           int
	Timeout       time.Duration
	MaxTokens     int
	Attempts      int
	ModelOverride string // when set, overrides the package Model const (e.g. a local server's model id)
}

// NewClient builds a Client from config.
func NewClient(cfg ClientConfig) *Client {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	maxTokens := cfg.MaxTokens
	if maxTokens == 0 {
		maxTokens = DefaultMaxTokens
	}
	attempts := cfg.Attempts
	if attempts < 1 {
		attempts = 1
	}
	keys := cfg.APIKeys
	if len(keys) == 0 {
		keys = []string{cfg.APIKey}
	}
	return &Client{
		baseURL:       strings.TrimRight(cfg.BaseURL, "/"),
		ring:          newKeyRing(keys),
		http:          &http.Client{Timeout: timeout},
		limiter:       limiter.New(cfg.RPM, cfg.RPD, time.Minute),
		maxTokens:     maxTokens,
		attempts:      attempts,
		modelOverride: cfg.ModelOverride,
	}
}

// DailyCount reports requests used today.
func (c *Client) DailyCount() int { return c.limiter.DailyCount() }

// DailyExhausted reports whether the daily cap is spent.
func (c *Client) DailyExhausted() bool { return c.limiter.DailyExhausted() }

// chatRequest / chatResponse mirror the OpenAI chat-completions wire shape.
type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	Temperature    float64         `json:"temperature"`
	MaxTokens      int             `json:"max_tokens"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type       string         `json:"type"`
	JSONSchema *jsonSchemaDef `json:"json_schema,omitempty"`
}

type jsonSchemaDef struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Complete sends one structured completion and returns the parsed object.
//
// It acquires a limiter slot, POSTs to the OpenAI-compatible endpoint, and
// repairs the reply. Transient failures retry up to Attempts times; a 401/403
// retires that key and moves to the next; a 429 waits out the provider's
// advertised delay on the same key instead of rotating onto a dead key.
func (c *Client) Complete(ctx context.Context, systemPrompt, userContent, schemaJSON string) (map[string]any, error) {
	if err := c.limiter.Acquire(); err != nil {
		return nil, err
	}
	consumed := false
	defer func() {
		if !consumed {
			c.limiter.Release()
		}
	}()

	var lastErr error
	tries := c.attempts
	if n := c.ring.len(); n > tries {
		tries = n
	}
	waits := 0
	for attempt := 1; attempt <= tries; {
		key, pos, live := c.ring.current()
		if !live {
			return nil, errAllKeysRejected
		}
		payload := chatRequest{
			Model:       c.modelOrConst(),
			Temperature: Temperature,
			MaxTokens:   c.maxTokens,
			Messages: []chatMessage{
				{Role: "system", Content: systemPrompt},
				{Role: "user", Content: userContent},
			},
		}
		if schemaJSON != "" {
			payload.ResponseFormat = &responseFormat{
				Type: "json_schema",
				JSONSchema: &jsonSchemaDef{
					Name:   ResponseSchemaName,
					Schema: json.RawMessage(schemaJSON),
				},
			}
		}
		body, err := json.Marshal(payload)
		if err != nil {
			c.limiter.Release()
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(body))
		if err != nil {
			c.limiter.Release()
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("complete: %w", err)
			if isTransient(lastErr) && attempt < tries {
				attempt++
				continue
			}
			return nil, lastErr
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<22))
		resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			var cr chatResponse
			if err := json.Unmarshal(data, &cr); err != nil || len(cr.Choices) == 0 {
				lastErr = fmt.Errorf("complete: bad success body")
				return nil, lastErr
			}
			raw := cr.Choices[0].Message.Content
			parsed, err := RepairJSON(raw)
			if err == nil {
				consumed = true
				return parsed, nil
			}
			// Unparseable reply: spend another attempt if one remains.
			lastErr = err
			if attempt < tries {
				attempt++
				continue
			}
			return nil, fmt.Errorf("complete: unparseable reply: %w", err)
		}

		// 429: the key is valid but throttled. Wait the advertised delay and
		// retry the same key; rotating would land on the dead key.
		if resp.StatusCode == http.StatusTooManyRequests {
			if waits < maxRateLimitWaits {
				waits++
				d := retryAfter(resp, data)
				log.Printf("extract: rate limited (429), waiting %s", d.Round(time.Millisecond))
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(d):
				}
				continue
			}
			return nil, fmt.Errorf("complete: HTTP 429: %s", safeTrunc(string(data), 500))
		}

		// 401/403: the key itself is bad. Retire it so it is never tried again.
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			c.ring.retire(pos)
			log.Printf("extract: API key %d/%d rejected (HTTP %d) - disabled", pos+1, c.ring.len(), resp.StatusCode)
			lastErr = fmt.Errorf("complete: HTTP %d: %s", resp.StatusCode, safeTrunc(string(data), 500))
			continue
		}

		// Other non-2xx: retry only when the status looks transient.
		lastErr = fmt.Errorf("complete: HTTP %d: %s", resp.StatusCode, safeTrunc(string(data), 500))
		if isTransient(lastErr) && attempt < tries {
			attempt++
			continue
		}
		return nil, lastErr
	}
	return nil, lastErr
}

// modelOrConst returns the override model id, or the package Model const.
func (c *Client) modelOrConst() string {
	if c.modelOverride != "" {
		return c.modelOverride
	}
	return Model
}

// endpoint returns the chat-completions URL.
func (c *Client) endpoint() string {
	url := c.baseURL
	if !strings.HasSuffix(url, "/chat/completions") {
		if !strings.HasSuffix(url, "/v1") {
			url += "/v1"
		}
		url += "/chat/completions"
	}
	return url
}
