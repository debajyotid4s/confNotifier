// OpenAI chat-completions wire shapes + transient-error classification.
// Split out of client.go so each file stays small.
package extract

import (
	"encoding/json"
	"strings"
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
