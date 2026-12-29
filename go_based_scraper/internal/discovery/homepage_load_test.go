// Homepage loading: cheapest address first, a reason for every failure, several
// sites at once in a stable order.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"confnotifier/internal/store"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fakeLoader(rt roundTrip) *homepageLoader {
	return &homepageLoader{http: &HTTPFetcher{tiers: []httpTier{{client: &http.Client{Transport: rt}}}}}
}

func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

func TestLoadUsesBareAddressWhenWWWFails(t *testing.T) {
	l := fakeLoader(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Host, "www.") {
			return nil, errors.New("certificate is not valid for www")
		}
		return reply(200, htmlPage("CVASU"))
	})
	_, url, tier, err := l.Load(context.Background(), "cvasu.ac.bd")
	if err != nil || url != "https://cvasu.ac.bd" || tier != tierRequests {
		t.Errorf("loaded %q via %q, err %v; want the bare address over plain HTTP", url, tier, err)
	}
}

func TestLoadSaysWhyItFailed(t *testing.T) {
	l := fakeLoader(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Host, "www.") {
			return nil, &net.DNSError{Err: "no such host", Name: r.URL.Host}
		}
		return reply(403, "")
	})
	_, _, _, err := l.Load(context.Background(), "x.edu.bd")
	if err == nil {
		t.Fatal("no error for a site that did not load")
	}
	for _, want := range []string{"https://www.x.edu.bd: http", "no such host", "https://x.edu.bd: http: HTTP 403", "https://x.edu.bd: browser"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "https://www.x.edu.bd: browser") {
		t.Error("tried Chrome on a host without a DNS record")
	}
}

func TestLoadHomepagesKeepsOrder(t *testing.T) {
	const delay = 60 * time.Millisecond
	l := fakeLoader(func(r *http.Request) (*http.Response, error) {
		time.Sleep(delay)
		return reply(200, htmlPage(r.URL.Host))
	})
	var domains []string
	for i := range 12 {
		domains = append(domains, fmt.Sprintf("site%d.edu", i))
	}
	start := time.Now()
	for i, ch := range loadHomepages(context.Background(), l, domains) {
		if p := <-ch; p.url != "https://www."+domains[i] {
			t.Errorf("page %d = %q, want %s", i, p.url, domains[i])
		}
	}
	if took := time.Since(start); took > 8*delay {
		t.Errorf("12 sites took %s, want them side by side", took)
	}
}

func TestFailedLinkWaitsForItsRetry(t *testing.T) {
	got := mergeEarlierRuns(
		[]string{"https://a.edu/conf", "https://b.edu/conf/"}, // both on their homepages
		[]string{"https://c.edu/conf"},
		[]string{"https://d.edu/conf"},
		[]store.SeenLink{{URL: "https://b.edu/conf"}},
	)
	if want := "https://a.edu/conf https://c.edu/conf https://d.edu/conf"; strings.Join(got, " ") != want {
		t.Errorf("links = %v, want %s", got, want)
	}
}

func TestCrtShFailedQueryKeepsTheOther(t *testing.T) {
	noCrtWait(t)
	acAsked := 0
	c := NewClient([]string{"ac.bd", "edu.bd"})
	c.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("q") == "ac.bd" {
			acAsked++
			return reply(502, "")
		}
		return reply(200, `[{"common_name":"icx.edu.bd","name_value":"icx.edu.bd"}]`)
	})}
	names, err := c.FetchCertificates(context.Background())
	if len(names) != 1 || names[0] != "icx.edu.bd" {
		t.Errorf("names = %v, want the edu.bd result", names)
	}
	if acAsked != crtAttempts {
		t.Errorf("asked %d times after a server error, want %d", acAsked, crtAttempts)
	}
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("err = %v, want the 502 reported", err)
	}
}
