// Package githubhttp contains the HTTP mechanics shared by GitHub clients.
package githubhttp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const userAgent = "GitDaily"

type Result struct {
	Status   int
	Location string
}

// RateLimitError reports a GitHub primary or secondary limit. Callers map it to
// their own published error and may extend a shared pause with RetryAt.
type RateLimitError struct {
	RetryAt time.Time
}

func (e *RateLimitError) Error() string { return "GitHub API rate limit reached" }

type Request struct {
	Method   string
	Path     string
	Token    string
	Accept   string
	Version  string
	Body     io.Reader
	Target   any
	MaxBytes int64
	NoBody   bool
}

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string, client *http.Client) *Client {
	if client == nil {
		client = NewHTTPClient(10 * time.Second)
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: client}
}

func (c *Client) BaseURL() string { return c.baseURL }

func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func NewProxyHTTPClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	client := NewHTTPClient(timeout)
	if proxyURL == "" {
		return client, nil
	}
	proxy, err := url.Parse(proxyURL)
	if err != nil || proxy.Host == "" || (proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "socks5") {
		return nil, fmt.Errorf("invalid proxy URL")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(proxy)
	client.Transport = transport
	return client, nil
}

func (c *Client) Do(ctx context.Context, spec Request) (Result, error) {
	request, err := http.NewRequestWithContext(ctx, spec.Method, c.baseURL+spec.Path, spec.Body)
	if err != nil {
		return Result{}, fmt.Errorf("create GitHub request")
	}
	accept := spec.Accept
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	request.Header.Set("Accept", accept)
	if spec.Version != "" {
		request.Header.Set("X-GitHub-Api-Version", spec.Version)
	}
	request.Header.Set("User-Agent", userAgent)
	if spec.Token != "" {
		request.Header.Set("Authorization", "Bearer "+spec.Token)
	}
	if spec.NoBody {
		request.Header.Set("Content-Length", "0")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return Result{}, fmt.Errorf("GitHub request failed")
	}
	defer response.Body.Close()
	result := Result{Status: response.StatusCode, Location: response.Header.Get("Location")}
	if limited := rateLimit(response); limited != nil {
		return result, limited
	}
	if spec.Target != nil && response.StatusCode == http.StatusOK {
		maxBytes := spec.MaxBytes
		if maxBytes <= 0 {
			maxBytes = 16 << 20
		}
		if err := json.NewDecoder(io.LimitReader(response.Body, maxBytes)).Decode(spec.Target); err != nil {
			return result, fmt.Errorf("invalid GitHub JSON")
		}
	}
	return result, nil
}

func rateLimit(response *http.Response) *RateLimitError {
	if response.StatusCode == http.StatusTooManyRequests || (response.StatusCode == http.StatusForbidden && (response.Header.Get("X-RateLimit-Remaining") == "0" || response.Header.Get("Retry-After") != "")) {
		now := time.Now()
		retryAt := now.Add(time.Minute)
		if reset, err := strconv.ParseInt(response.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && response.Header.Get("X-RateLimit-Remaining") == "0" {
			retryAt = time.Unix(reset, 0).Add(time.Second)
		}
		if seconds, err := strconv.ParseInt(response.Header.Get("Retry-After"), 10, 32); err == nil && seconds >= 0 {
			retryAt = now.Add(time.Duration(seconds+1) * time.Second)
		} else if when, err := http.ParseTime(response.Header.Get("Retry-After")); err == nil {
			retryAt = when.Add(time.Second)
		}
		if !retryAt.After(now) {
			retryAt = now.Add(time.Second)
		}
		return &RateLimitError{RetryAt: retryAt}
	}
	// GitHub secondary limits can return 403 without Retry-After and with
	// primary quota still available. A permissions 403 remains a normal error.
	if response.StatusCode == http.StatusForbidden {
		var payload struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&payload)
		message := strings.ToLower(payload.Message)
		if strings.Contains(message, "secondary rate limit") || strings.Contains(message, "abuse detection") || strings.Contains(message, "api rate limit exceeded") {
			return &RateLimitError{RetryAt: time.Now().Add(3 * time.Minute)}
		}
	}
	return nil
}
