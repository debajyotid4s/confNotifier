package main

import (
	"os"
	"strings"
)

// loadDotEnv reads ./config/.env and exports each key=value pair. It is a
// convenience for local runs; production deployments set real env vars.
func loadDotEnv() {
	for _, path := range []string{"config/.env", ".env"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range splitLines(string(data)) {
			line = trimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			for i := 0; i < len(line); i++ {
				if line[i] == '=' {
					key := trimSpace(line[:i])
					val := trimSpace(line[i+1:])
					val = stripQuotes(val)
					// .env is a local-dev convenience: it only supplies a default
					// for a variable that is not already set. Real environment
					// variables (docker run -e, CI, production secrets) always win,
					// so a committed placeholder can never override a real value.
					if os.Getenv(key) == "" {
						os.Setenv(key, val)
					}
					break
				}
			}
		}
	}
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, c := range s {
		if c == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(c)
	}
	return append(out, cur)
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}

func stripQuotes(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// hasDryRunFlag reports whether --dry-run (or -n) was passed after the
// subcommand. When set the scrape runs discovery/extraction/validation but
// writes nothing and posts no Telegram messages.
func hasDryRunFlag(args []string) bool {
	for _, a := range args {
		if a == "--dry-run" || a == "-n" {
			return true
		}
	}
	return false
}
