// Differential tests: the Go domain layer must produce the same answers as the
// Python scraper on the same inputs.
//
// The golden files are generated from the real Python functions by
// tools/golden/export_parity.py. When a difference is intentional (a Python
// bug fixed in Go), it is listed in divergences.go with a reason — silent
// differences are not allowed.
package golden

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// testdataDir locates testdata/ regardless of the package's working directory.
func testdataDir(t *testing.T) string {
	t.Helper()
	_, this, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve testdata directory")
	}
	dir := filepath.Join(filepath.Dir(this), "..", "..", "testdata", "golden")
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("golden files not generated: run tools/golden/export_parity.py: %v", err)
	}
	return dir
}

// load unmarshals a golden file into v.
func load(t *testing.T, name string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testdataDir(t), name+".json"))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("parse golden %s: %v", name, err)
	}
}

// goldenNow is the clock the exporter used; the year window depends on it.
func goldenNow(t *testing.T) time.Time {
	t.Helper()
	now, err := time.Parse("2006-01-02T15:04:05", goldenNowString)
	if err != nil {
		t.Fatalf("parse golden clock: %v", err)
	}
	return now
}

const goldenNowString = "2026-12-22T00:00:00"

// hostOf extracts the lowercase host from a URL for predicate tests.
func hostOf(raw string) string {
	for _, prefix := range []string{"https://", "http://"} {
		if len(raw) > len(prefix) && raw[:len(prefix)] == prefix {
			rest := raw[len(prefix):]
			for i := 0; i < len(rest); i++ {
				if rest[i] == '/' {
					return lower(rest[:i])
				}
			}
			return lower(rest)
		}
	}
	return ""
}

func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}
