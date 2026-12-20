// Package companieshouse is a client for the parts of the Companies House Public Data API
// that describe who runs and controls a company: its profile, officers and persons with
// significant control (PSCs).
//
// API reference: https://developer-specs.company-information.service.gov.uk/companies-house-public-data-api/reference
package companieshouse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

// DefaultBaseURL is the live Companies House Public Data API.
const DefaultBaseURL = "https://api.company-information.service.gov.uk"

// pageSize is the most items the API returns per page of a list.
const pageSize = 100

// ErrNotFound is returned when Companies House returns 404, for example for a company number
// that does not exist.
var ErrNotFound = errors.New("not found")

// Client calls the Companies House Public Data API. It waits on a token-bucket rate limiter
// before every request, since the API allows 600 requests per 5 minutes per key, and retries
// 429 and 5xx responses with exponential backoff.
type Client struct {
	apiKey     string
	baseURL    string
	http       *http.Client
	limiter    *rate.Limiter
	maxRetries int
}

// NewClient returns a client that authenticates with apiKey and sends at most rps requests
// per second on average, in bursts of up to burst.
func NewClient(apiKey string, rps float64, burst int) *Client {
	return &Client{
		apiKey:  apiKey,
		baseURL: DefaultBaseURL,
		http: &http.Client{
			Timeout: 15 * time.Second,
		},
		limiter:    rate.NewLimiter(rate.Limit(rps), burst),
		maxRetries: 3,
	}
}

// WithBaseURL overrides the API base URL.
func (c *Client) WithBaseURL(u string) *Client {
	c.baseURL = strings.TrimRight(u, "/")
	return c
}

// GetCompany returns the profile of the company with the given number.
func (c *Client) GetCompany(ctx context.Context, companyNumber string) (*CompanyProfile, error) {
	var resp CompanyProfile
	if err := c.fetch(ctx, "/company/"+url.PathEscape(companyNumber), &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetOfficers returns every officer of the company with the given number, current and
// resigned.
func (c *Client) GetOfficers(ctx context.Context, companyNumber string) ([]Officer, error) {
	return fetchAll[Officer](ctx, c, "/company/"+url.PathEscape(companyNumber)+"/officers")
}

// GetPSCs returns every person with significant control of the company with the given number,
// current and ceased.
func (c *Client) GetPSCs(ctx context.Context, companyNumber string) ([]PSC, error) {
	path := "/company/" + url.PathEscape(companyNumber) + "/persons-with-significant-control"
	return fetchAll[PSC](ctx, c, path)
}

// listResponse is one page of a list resource.
type listResponse[T any] struct {
	Items        []T `json:"items"`
	TotalResults int `json:"total_results"`
}

// fetchAll fetches every page of the list resource at path.
func fetchAll[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	var items []T
	for {
		q := url.Values{
			"items_per_page": {strconv.Itoa(pageSize)},
			"start_index":    {strconv.Itoa(len(items))},
		}
		var resp listResponse[T]
		if err := c.fetch(ctx, path+"?"+q.Encode(), &resp); err != nil {
			return nil, err
		}
		items = append(items, resp.Items...)
		if len(resp.Items) == 0 || len(items) >= resp.TotalResults {
			return items, nil
		}
	}
}

func (c *Client) fetch(ctx context.Context, path string, v any) error {
	u := c.baseURL + path
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryBackoff(attempt)):
			}
		}

		if err := c.limiter.Wait(ctx); err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		// The API key is the username; the password is always empty.
		req.SetBasicAuth(c.apiKey, "")
		req.Header.Set("Accept", "application/json")

		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			lastErr = fmt.Errorf("GET %s: %w", path, err)
			continue
		}

		switch {
		case resp.StatusCode == http.StatusNotFound:
			_ = resp.Body.Close()
			return fmt.Errorf("GET %s: %w", path, ErrNotFound)

		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("GET %s: status %d", path, resp.StatusCode)
			continue

		case resp.StatusCode != http.StatusOK:
			_ = resp.Body.Close()
			return fmt.Errorf("GET %s: unexpected status %d", path, resp.StatusCode)
		}

		err = json.NewDecoder(resp.Body).Decode(v)
		_ = resp.Body.Close()
		if err != nil {
			return fmt.Errorf("GET %s: decoding response: %w", path, err)
		}
		return nil
	}

	return fmt.Errorf("GET %s after %d retries: %w", path, c.maxRetries, lastErr)
}

func retryBackoff(attempt int) time.Duration {
	base := 500 * time.Millisecond
	// Exponential: 500ms, 1s, 2s
	d := min(base*(1<<uint(attempt-1)), 30*time.Second)
	// +0-20% jitter
	jitter := time.Duration(rand.Int64N(int64(d / 5)))
	return d + jitter
}
