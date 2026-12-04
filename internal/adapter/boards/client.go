package boards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// AllowedHosts are the only hosts the service ever contacts. Providers call
// fixed URLs; anything else is refused (defense against SSRF if a URL ever
// becomes user-influenced).
var AllowedHosts = map[string]bool{
	"remotive.com": true, "remoteok.com": true, "himalayas.app": true, "jobicy.com": true,
	"weworkremotely.com": true, "www.workingnomads.com": true, "jobspresso.co": true, "hn.algolia.com": true,
	"www.realworkfromanywhere.com": true, "remotefirstjobs.com": true, "nodesk.co": true, "remotewoman.com": true,
	"larajobs.com": true, "cryptocurrencyjobs.co": true, "dribbble.com": true,
}

// userAgent is generic: never send personal details to third parties.
const userAgent = "job-board-viewer/0.1 (personal, local use)"

const defaultMaxBytes = 5 << 20

// Fetcher performs GET requests for providers.
type Fetcher interface {
	Get(ctx context.Context, rawURL, accept string, maxBytes int64) ([]byte, error)
}

// Client is the only way providers reach the network: HTTPS to allowlisted
// hosts, no redirects, a timeout and a response-size cap.
type Client struct {
	http *http.Client
}

// NewClient builds the allowlisted HTTP client.
func NewClient(timeout time.Duration) *Client {
	return &Client{http: &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirects are not allowed") },
	}}
}

// Get fetches rawURL and returns at most maxBytes of body.
func (c *Client) Get(ctx context.Context, rawURL, accept string, maxBytes int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "https" || !AllowedHosts[u.Hostname()] {
		return nil, fmt.Errorf("refusing to fetch non-allowlisted URL host %q", u.Hostname())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", res.StatusCode, u.Hostname())
	}
	if res.ContentLength > maxBytes {
		return nil, fmt.Errorf("response from %s too large", u.Hostname())
	}
	// Read one byte past the cap so an oversized body is detected, not truncated.
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("response from %s too large", u.Hostname())
	}
	return body, nil
}

func getJSON(ctx context.Context, f Fetcher, rawURL string, maxBytes int64, dst any) error {
	body, err := f.Get(ctx, rawURL, "application/json", maxBytes)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("decoding %s: %w", rawURL, err)
	}
	return nil
}
