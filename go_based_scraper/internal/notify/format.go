package notify

import (
	"fmt"
	"html"
	"strings"
)

// shortTitle truncates a title to its first meaningful token, dropping a
// comma/paren/colon tail and whitespace.
func shortTitle(title string, width int) string {
	s := title
	for _, sep := range []string{",", "(", ":"} {
		if i := strings.Index(s, sep); i >= 0 {
			s = s[:i]
		}
	}
	s = strings.TrimSpace(s)
	if width > 0 && len(s) > width {
		// Keep it simple: hard truncate, do not add an ellipsis. The message
		// already carries the full title above.
		s = s[:width]
	}
	return s
}

// escapeHTML wraps html.EscapeString but treats nil as empty so callers can
// pass optional fields directly. Mirrors utils.escape_html (quote=False).
func escapeHTML(text any) string {
	if text == nil {
		return ""
	}
	return html.EscapeString(fmt.Sprintf("%v", text))
}
