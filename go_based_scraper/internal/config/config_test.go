package config

import (
	"slices"
	"strings"
	"testing"
)

func TestRequireNamesEveryMissingVariable(t *testing.T) {
	t.Setenv("CFG_SET", "x")
	t.Setenv("CFG_EMPTY", "")
	t.Setenv("CFG_BLANK", "  ")
	if err := Require("CFG_SET"); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	err := Require("CFG_SET", "CFG_EMPTY", "CFG_BLANK")
	if err == nil || strings.Contains(err.Error(), "CFG_SET") ||
		!strings.Contains(err.Error(), "CFG_EMPTY") || !strings.Contains(err.Error(), "CFG_BLANK") {
		t.Errorf("error = %v, want CFG_EMPTY and CFG_BLANK only", err)
	}
}

// The scraper must start without the API's secrets, and skip unset spare keys.
func TestLoadScraper(t *testing.T) {
	for _, name := range []string{"JWT_SECRET", "NOTIFY_SECRET", "PORT", "OPENAI_API_KEY_2"} {
		t.Setenv(name, "")
	}
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("OPENAI_BASE_URL", "https://llm.example/v1")
	t.Setenv("OPENAI_API_KEY", " key1 ")
	t.Setenv("OPENAI_API_KEY_3", "key3")
	c, err := LoadScraper()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.OpenAIKeys, []string{"key1", "key3"}) || c.OpenAIBaseURL != "https://llm.example/v1" {
		t.Errorf("got %+v", c)
	}
	t.Setenv("OPENAI_API_KEY", "")
	if _, err := LoadScraper(); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Errorf("error = %v, want OPENAI_API_KEY", err)
	}
}
