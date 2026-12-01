package github

import (
	"context"
	"encoding/json"
	"fmt"
	source "gitdaily/api/internal/contracts/github"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type StarredRepository = source.StarredRepository

type StarClient struct {
	baseURL string
	http    *http.Client
}

type AuthorizationError = source.AuthorizationError

type PermissionError = source.PermissionError

type RateLimitError = source.RateLimitError

var repositoryID = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

func NewStarClient(baseURL, proxyURL string) (*StarClient, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxyURL != "" {
		proxy, err := url.Parse(proxyURL)
		if err != nil || proxy.Host == "" || (proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "socks5") {
			return nil, fmt.Errorf("invalid GitHub OAuth proxy")
		}
		transport.Proxy = http.ProxyURL(proxy)
	}
	return &StarClient{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{
		Transport: transport, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *StarClient) ListStarred(ctx context.Context, token string) ([]StarredRepository, error) {
	result := make([]StarredRepository, 0)
	for page := 1; page <= 100; page++ {
		path := "/user/starred?per_page=100&page=" + strconv.Itoa(page)
		var items []wireStarredRepository
		status, err := c.request(ctx, token, http.MethodGet, path, &items)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, statusError(status)
		}
		for _, item := range items {
			if item.Repository.ID <= 0 || !repositoryID.MatchString(item.Repository.FullName) {
				return nil, fmt.Errorf("invalid starred repository data")
			}
			if item.Repository.Topics == nil {
				item.Repository.Topics = []string{}
			}
			result = append(result, StarredRepository{Repository: item.Repository.repository(), StarredAt: item.StarredAt})
		}
		if len(items) < 100 {
			return result, nil
		}
	}
	return nil, fmt.Errorf("GitHub starred repository list is too large")
}

func (c *StarClient) Star(ctx context.Context, token, repository string) error {
	if !repositoryID.MatchString(repository) {
		return fmt.Errorf("invalid repository identifier")
	}
	status, err := c.request(ctx, token, http.MethodPut, "/user/starred/"+repository, nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent {
		return statusError(status)
	}
	return nil
}

func (c *StarClient) IsStarred(ctx context.Context, token, repository string) (bool, error) {
	if !repositoryID.MatchString(repository) {
		return false, fmt.Errorf("invalid repository identifier")
	}
	status, err := c.request(ctx, token, http.MethodGet, "/user/starred/"+repository, nil)
	if err != nil {
		return false, err
	}
	switch status {
	case http.StatusNoContent:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, statusError(status)
	}
}

func (c *StarClient) Unstar(ctx context.Context, token, repository string) error {
	if !repositoryID.MatchString(repository) {
		return fmt.Errorf("invalid repository identifier")
	}
	status, err := c.request(ctx, token, http.MethodDelete, "/user/starred/"+repository, nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusNotFound {
		return statusError(status)
	}
	return nil
}

func (c *StarClient) request(ctx context.Context, token, method, path string, target any) (int, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
	if err != nil {
		return 0, fmt.Errorf("create GitHub Star request")
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/vnd.github.star+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "GitDaily")
	if method == http.MethodPut {
		request.Header.Set("Content-Length", "0")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, fmt.Errorf("GitHub Star request failed")
	}
	defer response.Body.Close()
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
		return response.StatusCode, &RateLimitError{RetryAt: retryAt}
	}
	if target != nil && response.StatusCode == http.StatusOK {
		if err := json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(target); err != nil {
			return response.StatusCode, fmt.Errorf("invalid GitHub Star response")
		}
	}
	return response.StatusCode, nil
}

func statusError(status int) error {
	if status == http.StatusUnauthorized {
		return AuthorizationError{}
	}
	if status == http.StatusForbidden {
		return PermissionError{}
	}
	return fmt.Errorf("GitHub Star request returned HTTP %d", status)
}
