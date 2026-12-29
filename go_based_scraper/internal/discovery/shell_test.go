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
	// Cloudflare adds its script to ordinary pages too (icece.org.bd).
	script := `<script src="/cdn-cgi/challenge-platform/scripts/jsd/main.js"></script>`
	if LooksLikeShell(long + strings.Repeat("<p>Important dates and venue.</p>", 40) + script) {
		t.Error("an ordinary page with the Cloudflare script must not be a shell")
	}
	if !LooksLikeShell("<p>" + strings.Repeat("Checking your browser. ", 10) + "</p>" + script) {
		t.Error("a short page with the Cloudflare script must be a shell")
	}
}
