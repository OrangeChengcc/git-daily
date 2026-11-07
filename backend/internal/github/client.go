package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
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
	pause   SyncPause
}

// UsePause configures the process pause before requests start. OAuth clients
// are separate and do not use this background credential's pause.
func (c *Client) UsePause(pause SyncPause) { c.pause = pause }

func (c *Client) rateLimited(until time.Time) error {
	if c.pause != nil {
		c.pause.Extend(until)
	}
	return &RateLimitError{RetryAt: until}
}

func NewClient(baseURL, token string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), token: token, http: &http.Client{
		Timeout: 10 * time.Second,
		// A configured upstream must never redirect a credential-bearing request.
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

var repositoryID = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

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

type README struct {
	Name        string
	Path        string
	SHA         string // README blob SHA
	CommitSHA   string // Repository commit used to resolve relative files
	Content     string
	Encoding    string
	HTMLURL     string `json:"html_url"`
	DownloadURL string `json:"download_url"`
}

// ErrNoREADME is only returned after a successful commit lookup followed by a
// README 404. Repository/commit 404s and authorization failures remain errors.
var ErrNoREADME = errors.New("repository has no README")

func (c *Client) GetREADME(ctx context.Context, id string) (README, error) {
	if !repositoryID.MatchString(id) {
		return README{}, fmt.Errorf("invalid repository identifier")
	}
	// Pin the snapshot to a repository commit. The README response's sha is a
	// blob identifier and cannot be used as a ref for linked images or files.
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := c.getJSON(ctx, "/repos/"+id+"/commits?per_page=1", &commits, 1<<20); err != nil {
		return README{}, err
	}
	if len(commits) == 0 || !commitID.MatchString(commits[0].SHA) {
		return README{}, fmt.Errorf("invalid GitHub commit")
	}
	commitSHA := commits[0].SHA
	var payload struct {
		Name        string `json:"name"`
		Path        string `json:"path"`
		SHA         string `json:"sha"`
		Content     string `json:"content"`
		Encoding    string `json:"encoding"`
		HTMLURL     string `json:"html_url"`
		DownloadURL string `json:"download_url"`
	}
	if err := c.getJSONVersion(ctx, "/repos/"+id+"/readme?ref="+commitSHA, &payload, 4<<20, "2022-11-28"); err != nil {
		var status *httpStatusError
		if errors.As(err, &status) && status.code == http.StatusNotFound {
			return README{}, ErrNoREADME
		}
		return README{}, err
	}
	if payload.Name == "" || payload.Path == "" || payload.SHA == "" || payload.Content == "" || payload.Encoding != "base64" {
		return README{}, fmt.Errorf("incomplete GitHub README data")
	}
	content, err := base64.StdEncoding.DecodeString(payload.Content)
	if err != nil {
		return README{}, fmt.Errorf("invalid GitHub README encoding")
	}
	if len(content) == 0 || len(content) > 1<<20 {
		return README{}, fmt.Errorf("GitHub README exceeds 1 MiB limit")
	}
	return README{Name: payload.Name, Path: payload.Path, SHA: payload.SHA, CommitSHA: commitSHA, Content: string(content), Encoding: payload.Encoding, HTMLURL: payload.HTMLURL, DownloadURL: payload.DownloadURL}, nil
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
	repo, err := c.getRepository(ctx, "/repos/"+id)
	var status *httpStatusError
	if errors.As(err, &status) && status.code == http.StatusMovedPermanently {
		// GitHub moves repository paths to their stable numeric endpoint. Build
		// a fresh request only after validating the configured API origin/path.
		if numericID, ok := c.movedRepositoryID(status.location); ok {
			return c.GetRepositoryByID(ctx, numericID)
		}
	}
	return repo, err
}

// GetRepositoryByID preserves repository identity across renames, transfers,
// and reuse of the old owner/name by an unrelated repository.
func (c *Client) GetRepositoryByID(ctx context.Context, id int64) (Repository, error) {
	if id <= 0 {
		return Repository{}, fmt.Errorf("invalid GitHub repository ID")
	}
	repo, err := c.getRepository(ctx, "/repositories/"+strconv.FormatInt(id, 10))
	if err != nil {
		return Repository{}, err
	}
	if repo.ID != id {
		return Repository{}, fmt.Errorf("GitHub repository ID mismatch")
	}
	return repo, nil
}

func (c *Client) movedRepositoryID(location string) (int64, bool) {
	base, err := url.Parse(c.baseURL + "/")
	if err != nil || location == "" {
		return 0, false
	}
	target, err := url.Parse(location)
	if err != nil {
		return 0, false
	}
	originalPath := target.Path
	target = base.ResolveReference(target)
	prefix := base.Path + "repositories/"
	if target.Scheme != base.Scheme || target.Host != base.Host || target.User != nil || target.RawQuery != "" || target.ForceQuery || target.Fragment != "" || target.RawPath != "" || target.Path != originalPath || !strings.HasPrefix(target.Path, prefix) {
		return 0, false
	}
	value := strings.TrimPrefix(target.Path, prefix)
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

func (c *Client) getRepository(ctx context.Context, path string) (Repository, error) {
	var repo Repository
	if err := c.getJSON(ctx, path, &repo, 2<<20); err != nil {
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

type httpStatusError struct {
	code     int
	location string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("GitHub returned HTTP %d", e.code)
}

func (c *Client) getJSON(ctx context.Context, path string, result any, maxBytes int64) error {
	return c.getJSONVersion(ctx, path, result, maxBytes, "2022-11-28")
}

func (c *Client) getJSONVersion(ctx context.Context, path string, result any, maxBytes int64, version string) error {
	if c.pause != nil {
		if until := c.pause.Until(); until.After(time.Now()) {
			return &RateLimitError{RetryAt: until}
		}
	}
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
		return c.rateLimited(retryAt)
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
			return c.rateLimited(time.Now().Add(3 * time.Minute))
		}
	}
	if response.StatusCode != http.StatusOK {
		return &httpStatusError{code: response.StatusCode, location: response.Header.Get("Location")}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxBytes)).Decode(result); err != nil {
		return fmt.Errorf("invalid GitHub JSON")
	}
	return nil
}
