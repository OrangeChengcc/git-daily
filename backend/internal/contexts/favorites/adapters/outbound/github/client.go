package github

import (
	"context"
	"errors"
	"fmt"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	"gitdaily/api/internal/platform/githubhttp"
	source "gitdaily/api/internal/shared/github"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

type StarredRepository = favoritesapi.StarredRepository

type StarClient struct {
	http *githubhttp.Client
}

type AuthorizationError = favoritesapi.AuthorizationError

type PermissionError = favoritesapi.PermissionError

type RateLimitError = source.RateLimitError

var repositoryID = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

func NewStarClient(baseURL, proxyURL string) (*StarClient, error) {
	client, err := githubhttp.NewProxyHTTPClient(proxyURL, 15*time.Second)
	if err != nil {
		return nil, fmt.Errorf("invalid GitHub OAuth proxy")
	}
	return &StarClient{http: githubhttp.NewClient(baseURL, client)}, nil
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
	result, err := c.http.Do(ctx, githubhttp.Request{
		Method: method, Path: path, Token: token,
		Accept: "application/vnd.github.star+json", Version: "2022-11-28",
		Target: target, MaxBytes: 16 << 20, NoBody: method == http.MethodPut,
	})
	var limited *githubhttp.RateLimitError
	if errors.As(err, &limited) {
		return result.Status, &RateLimitError{RetryAt: limited.RetryAt}
	}
	return result.Status, err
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
