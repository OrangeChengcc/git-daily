package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Repository retains the selected top-level fields and the requested owner/license values.
// All other upstream fields are ignored.
type Owner struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
}

type License struct {
	SPDXID string `json:"spdx_id"`
	Name   string `json:"name"`
}
type Repository struct {
	Owner            *Owner    `json:"owner,omitempty"`
	License          *License  `json:"license,omitempty"`
	ID               int64     `json:"id"`
	Name             string    `json:"name"`
	FullName         string    `json:"full_name"`
	HTMLURL          string    `json:"html_url"`
	Description      *string   `json:"description"`
	Language         *string   `json:"language"`
	Stars            *int64    `json:"stargazers_count"`
	Forks            *int64    `json:"forks_count"`
	SubscribersCount *int64    `json:"subscribers_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	PushedAt         time.Time `json:"pushed_at"`
	OpenIssues       int64     `json:"open_issues_count"`
	DefaultBranch    string    `json:"default_branch"`
	Topics           []string  `json:"topics"`
	Homepage         *string   `json:"homepage"`
	Archived         bool      `json:"archived"`
	Disabled         bool      `json:"disabled"`
	Visibility       string    `json:"visibility"`
	Fork             bool      `json:"fork"`
	IsTemplate       bool      `json:"is_template"`
	CloneURL         string    `json:"clone_url"`
	SSHURL           string    `json:"ssh_url"`
}

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), token: token, http: &http.Client{
		Timeout: 10 * time.Second,
		// A configured upstream must never redirect a credential-bearing request.
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

var repositoryID = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type RateLimitError struct {
	RetryAt time.Time
}

func (e *RateLimitError) Error() string {
	return "GitHub API rate limit reached"
}

type SearchResult struct {
	TotalCount int          `json:"total_count"`
	Incomplete bool         `json:"incomplete_results"`
	Items      []Repository `json:"items"`
}

// Search only discovers repositories; full metadata must come from GetRepository.
func (c *Client) SearchRepositories(ctx context.Context, query string, page int) (SearchResult, error) {
	if page < 1 || page > 10 {
		return SearchResult{}, fmt.Errorf("GitHub search page must be between 1 and 10")
	}
	params := url.Values{"q": {query}, "sort": {"stars"}, "order": {"desc"}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}
	var result SearchResult
	if err := c.getJSON(ctx, "/search/repositories?"+params.Encode(), &result, 8<<20); err != nil {
		return SearchResult{}, err
	}
	if result.Incomplete {
		return SearchResult{}, fmt.Errorf("GitHub search returned incomplete results")
	}
	for _, repo := range result.Items {
		if repo.ID <= 0 || !repositoryID.MatchString(repo.FullName) {
			return SearchResult{}, fmt.Errorf("invalid repository in GitHub search")
		}
	}
	return result, nil
}

func (c *Client) GetRepository(ctx context.Context, id string) (Repository, error) {
	if !repositoryID.MatchString(id) {
		return Repository{}, fmt.Errorf("invalid repository identifier")
	}
	var repo Repository
	if err := c.getJSON(ctx, "/repos/"+id, &repo, 2<<20); err != nil {
		return Repository{}, err
	}
	if repo.ID <= 0 || repo.Stars == nil || repo.Forks == nil || *repo.Stars < 0 || *repo.Forks < 0 || repo.OpenIssues < 0 || repo.Name == "" || !repositoryID.MatchString(repo.FullName) || repo.HTMLURL == "" || repo.CloneURL == "" || repo.SSHURL == "" || repo.SubscribersCount == nil || *repo.SubscribersCount < 0 || (repo.Visibility != "public" && repo.Visibility != "private" && repo.Visibility != "internal") || repo.CreatedAt.IsZero() || repo.UpdatedAt.IsZero() {
		return Repository{}, fmt.Errorf("incomplete GitHub repository data")
	}
	if repo.Topics == nil {
		repo.Topics = []string{}
	}
	return repo, nil
}

func (c *Client) getJSON(ctx context.Context, path string, result any, maxBytes int64) error {
	return c.getJSONVersion(ctx, path, result, maxBytes, "2022-11-28")
}

func (c *Client) getJSONVersion(ctx context.Context, path string, result any, maxBytes int64, version string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("create GitHub request")
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", version)
	request.Header.Set("User-Agent", "GitDaily")
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("GitHub request failed")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests || (response.StatusCode == http.StatusForbidden && (response.Header.Get("X-RateLimit-Remaining") == "0" || response.Header.Get("Retry-After") != "")) {
		retryAt := time.Now().Add(time.Minute)
		if reset, err := strconv.ParseInt(response.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && response.Header.Get("X-RateLimit-Remaining") == "0" {
			retryAt = time.Unix(reset, 0).Add(time.Second)
		}
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil {
			retryAt = time.Now().Add(time.Duration(seconds+1) * time.Second)
		}
		return &RateLimitError{RetryAt: retryAt}
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxBytes)).Decode(result); err != nil {
		return fmt.Errorf("invalid GitHub JSON")
	}
	return nil
}
