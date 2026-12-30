// Small crypto / IO helpers used by the FCM client. Kept local to avoid pulling
// in extra dependencies for a handful of stdlib calls.
package api

import (
	"encoding/base64"
	"os"
)

// base64URLDecode decodes a URL-safe base64 string (with or without padding).
func base64URLDecode(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// readFile reads a file, returning an empty slice and error on failure.
func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// claimContains reports whether a JWT claim array contains a value.
func claimContains(claims []string, want string) bool {
	for _, c := range claims {
		if c == want {
			return true
		}
	}
	return false
}
