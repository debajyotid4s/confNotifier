package main

import (
	"os"
	"strings"
)

// loadDotEnv reads config/.env and .env for local runs. A variable that is
// already set always wins, so a file can never override a real secret.
func loadDotEnv() {
	for _, path := range []string{"config/.env", ".env"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
			key = strings.TrimSpace(key)
			if !ok || key == "" || strings.HasPrefix(key, "#") || os.Getenv(key) != "" {
				continue
			}
			val = strings.TrimSpace(val)
			if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
				val = val[1 : len(val)-1]
			}
			os.Setenv(key, val)
		}
	}
}
