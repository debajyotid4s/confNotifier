package extract

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// maxRateLimitWaits bounds how long one completion will sit waiting out 429s
// before handing the URL back to the pipeline (which retries it next run).
const maxRateLimitWaits = 4

// retryInRE matches the retry delay providers put in the 429 message body,
// e.g. Groq: "Please try again in 7.725s".
var retryInRE = regexp.MustCompile(`(?i)(?:try again in|retry after)\s*([0-9]+(?:\.[0-9]+)?)\s*(ms|s)?`)

// retryAfter returns how long to wait after a 429: the Retry-After header when
// present, else the delay embedded in the body, else a conservative default.
// The result is clamped to [1s, 60s] so a bad value cannot stall a run.
func retryAfter(resp *http.Response, body []byte) time.Duration {
	if v := strings.TrimSpace(resp.Header.Get("Retry-After")); v != "" {
		if secs, err := strconv.ParseFloat(v, 64); err == nil {
			return clampWait(time.Duration(secs * float64(time.Second)))
		}
	}
	if m := retryInRE.FindSubmatch(body); m != nil {
		if v, err := strconv.ParseFloat(string(m[1]), 64); err == nil {
			d := time.Duration(v * float64(time.Second))
			if strings.EqualFold(string(m[2]), "ms") {
				d = time.Duration(v * float64(time.Millisecond))
			}
			return clampWait(d)
		}
	}
	return 20 * time.Second
}

func clampWait(d time.Duration) time.Duration {
	if d < time.Second {
		return time.Second
	}
	if d > time.Minute {
		return time.Minute
	}
	return d
}
