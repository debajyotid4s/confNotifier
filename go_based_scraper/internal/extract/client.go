package extract

import (
	"net/http"
	"strings"
	"time"
)

// Client is a single OpenAI-compatible endpoint + its per-key quota pool.
type Client struct {
	baseURL   string
	pool      *keyPool
	http      *http.Client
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
	TPM           int // per-key tokens per minute; 0 disables token pacing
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
		pool:          newKeyPool(keys, cfg.RPM, cfg.RPD, cfg.TPM),
		http:          &http.Client{Timeout: timeout},
		maxTokens:     maxTokens,
		attempts:      attempts,
		modelOverride: cfg.ModelOverride,
	}
}

// DailyCount reports requests used today across all keys.
func (c *Client) DailyCount() int { return c.pool.dailyCount() }

// DailyExhausted reports that no live key has daily budget left.
func (c *Client) DailyExhausted() bool { return c.pool.allExhausted() }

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
