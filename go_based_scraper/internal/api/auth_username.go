package api

import (
	"crypto/rand"
	"math/big"
)

// generateUsernameCandidate builds a random "AdjNoun##" username.
var (
	adjjectives = []string{"Quiet", "Bright", "Calm", "Swift", "Bold", "Kind", "Wise", "Neat",
		"Lively", "Hazy", "Cool", "Warm", "Merry", "Sly", "Keen", "Gentle", "Amber", "Crimson", "Silver", "Golden"}
	nouns = []string{"Comet", "River", "Forest", "Falcon", "Panda", "Tiger", "Ocean", "Meadow",
		"Summit", "Harbor", "Canyon", "Valley", "Aurora", "Echo", "Beacon", "Voyager", "Pixel", "Vector", "Orbit", "Quark"}
)

func generateUsernameCandidate() string {
	return pick(adjjectives) + pick(nouns) + randInt(10, 99)
}

func pick(items []string) string {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(items))))
	if err != nil || n.Int64() < 0 {
		return items[0]
	}
	return items[n.Int64()]
}

func randInt(min, max int) string {
	if min >= max {
		return "0"
	}
	range_ := max - min + 1
	n, err := rand.Int(rand.Reader, big.NewInt(int64(range_)))
	if err != nil || n.Int64() < 0 {
		return "0"
	}
	return itoa(min + int(n.Int64()))
}

// itoa is a tiny int-to-string.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
