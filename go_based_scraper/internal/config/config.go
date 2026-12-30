// Package config loads the environment variables each command needs and names
// every missing one in a single error (whitespace-only counts as missing).
package config

import (
	"fmt"
	"os"
	"strings"
)

// Scraper is what the scrape and verify commands need.
type Scraper struct {
	OpenAIBaseURL string
	OpenAIKeys    []string // in rotation order
}

// LoadScraper reads the scraper's variables. OPENAI_API_KEY_2 and _3 are
// optional: without them there are fewer keys to rotate through.
func LoadScraper() (*Scraper, error) {
	if err := Require("DATABASE_URL", "OPENAI_API_KEY", "OPENAI_BASE_URL"); err != nil {
		return nil, err
	}
	c := &Scraper{OpenAIBaseURL: os.Getenv("OPENAI_BASE_URL")}
	for _, name := range []string{"OPENAI_API_KEY", "OPENAI_API_KEY_2", "OPENAI_API_KEY_3"} {
		if key := strings.TrimSpace(os.Getenv(name)); key != "" {
			c.OpenAIKeys = append(c.OpenAIKeys, key)
		}
	}
	return c, nil
}

// Require returns one error listing every named variable that is unset or blank.
func Require(names ...string) error {
	var missing []string
	for _, name := range names {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}
