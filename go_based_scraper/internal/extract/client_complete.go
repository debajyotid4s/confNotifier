// The completion call: key-pool acquire, request, retry/retire policy.
// Split out of client.go so each file stays small.
package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// Complete sends one structured completion and returns the parsed object.
//
// Each request reserves a slot and a token budget on one specific key, so keys
// with independent quotas are used in parallel. Transient failures retry up to
// Attempts times; 401/403 retires that key; 429 waits out the provider's
// advertised delay and retries.
func (c *Client) Complete(ctx context.Context, systemPrompt, userContent, schemaJSON string) (map[string]any, error) {
	var lastErr error
	tries := c.attempts
	if n := c.pool.len(); n > tries {
		tries = n
	}
	waits := 0
	tokens := estimateTokens(systemPrompt, userContent, c.maxTokens)
	for attempt := 1; attempt <= tries; {
		slot, pos, err := c.pool.acquire(ctx, tokens)
		if err != nil {
			return nil, err
		}
		key := slot.key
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
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(body))
		if err != nil {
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

		// 429 means our token estimate was low (or another client used the
		// key). Wait the advertised delay, then let acquire pace the retry.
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
			c.pool.retire(pos)
			log.Printf("extract: API key %d/%d rejected (HTTP %d) - disabled", pos+1, c.pool.len(), resp.StatusCode)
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
