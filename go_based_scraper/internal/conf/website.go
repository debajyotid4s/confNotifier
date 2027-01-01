// The address a conference is saved under.
package conf

import (
	"net/url"
	"strings"
)

// ConferenceWebsite returns the website to save: the one the model reported, or
// the page it was read from when the reported one cannot be right:
//   - empty, or not a web address;
//   - on a host that is neither the page's own nor named in its text, so the
//     model made it up;
//   - a university's homepage, which would make every later conference of that
//     university look like a duplicate of this one.
func ConferenceWebsite(reported, source, pageText string) string {
	reported = strings.TrimSpace(reported)
	u, err := url.Parse(reported)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return source
	}
	s, err := url.Parse(source)
	if err != nil {
		return source
	}
	host, sourceHost := bareHost(u), bareHost(s)
	if host != sourceHost && !strings.Contains(strings.ToLower(pageText), host) {
		return source
	}
	if strings.Trim(u.Path, "/") == "" && u.RawQuery == "" && isUniversityHost(host) {
		return source
	}
	return reported
}

// SiteHost returns the host of a web address, without www.
func SiteHost(website string) string {
	u := parseSimpleURL(strings.TrimSpace(website))
	if u == nil {
		return ""
	}
	return strings.TrimPrefix(u.Host, "www.")
}

func bareHost(u *url.URL) string {
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// isUniversityHost matches a university's own domain (sust.edu, kuet.ac.bd), not
// a host under it (icerie2027.sust.edu).
func isUniversityHost(host string) bool {
	for _, suffix := range []string{".ac.bd", ".edu.bd", ".edu"} {
		if name, ok := strings.CutSuffix(host, suffix); ok {
			return name != "" && !strings.Contains(name, ".")
		}
	}
	return false
}
