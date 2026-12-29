package discovery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"regexp"
	"strings"
	"time"
)

// Some university sites refuse every automated visitor, or every visitor from a
// data centre. The Internet Archive's public copy is the last way to read them.
const (
	// archiveHomepageAge is how old a homepage copy may be. Old copies still
	// link to department and conference sites.
	archiveHomepageAge = 365 * 24 * time.Hour
	// archivePageAge is stricter: deadlines are read from these pages.
	archivePageAge = 60 * 24 * time.Hour
)

// ArchiveFetcher reads the newest good copy of a page from web.archive.org.
type ArchiveFetcher struct {
	client *http.Client
	base   string
}

// NewArchiveFetcher builds the production archive fetcher.
func NewArchiveFetcher() *ArchiveFetcher {
	return &ArchiveFetcher{client: &http.Client{Timeout: 45 * time.Second}, base: "https://web.archive.org"}
}

// archiveUserAgent names the client: the archive turns away library defaults.
const archiveUserAgent = "conference-deadline-tracker/1.0"

// archiveLink matches the prefix the archive puts before every link.
var archiveLink = regexp.MustCompile(`(?:(?:https?:)?//web\.archive\.org)?/web/\d{14}(?:[a-z]{2}_)?/`)

// fetch returns the newest copy that was a real page, with its original links,
// and when it was taken.
func (a *ArchiveFetcher) fetch(ctx context.Context, url string, maxAge time.Duration) (string, time.Time, error) {
	if a == nil {
		return "", time.Time{}, errors.New("archive: unavailable")
	}
	// The newest copy is often of the block page itself, so ask for status 200.
	found, err := a.get(ctx, a.base+"/cdx/search/cdx?filter=statuscode:200&filter=mimetype:text/html&limit=-1&fl=timestamp,original&url="+neturl.QueryEscape(url))
	if err != nil {
		return "", time.Time{}, err
	}
	stamp, original, ok := strings.Cut(strings.TrimSpace(found), " ")
	taken, err := time.Parse("20060102150405", stamp)
	if !ok || err != nil {
		return "", time.Time{}, errors.New("archive: no copy")
	}
	if nowTime().Sub(taken) > maxAge {
		return "", taken, fmt.Errorf("archive: newest copy is from %s", taken.Format(time.DateOnly))
	}
	body, err := a.get(ctx, a.base+"/web/"+stamp+"if_/"+original)
	if err != nil {
		return "", taken, err
	}
	return archiveLink.ReplaceAllString(body, ""), taken, nil
}

func (a *ArchiveFetcher) get(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", archiveUserAgent)
	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("archive: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("archive: %w", httpStatusError(resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchBytes))
	if err != nil {
		return "", fmt.Errorf("archive: %w", err)
	}
	return string(body), nil
}
