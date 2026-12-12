package discovery

import (
	"strings"
	"testing"
)

func TestLooksLikeShell(t *testing.T) {
	long := "<html><body><p>" + strings.Repeat("call for papers deadline ", 20) + "</p></body></html>"
	if !LooksLikeShell("") {
		t.Error("empty body must be a shell")
	}
	if !LooksLikeShell("<html><body>Coming soon</body></html>") {
		t.Error("short body must be a shell")
	}
	if !LooksLikeShell(`<html><body><h1>Just a moment...</h1></body></html>`) {
		t.Error("cloudflare challenge must be a shell")
	}
	if LooksLikeShell(long) {
		t.Error("real page must not be a shell")
	}
}
