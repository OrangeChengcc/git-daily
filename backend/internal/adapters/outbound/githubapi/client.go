package githubapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"gitdaily/api/internal/platform/githubhttp"
	source "gitdaily/api/internal/shared/github"
)

type Owner = source.Owner

type License = source.License

// Repository retains the selected top-level fields and the requested owner/license values.
// All other upstream fields are ignored.
type Repository = source.Repository

type RateLimitError = source.RateLimitError

type SearchResult = source.SearchResult

type README = source.README

// ErrNoREADME is only returned after a successful commit lookup followed by a
// README 404. Repository/commit 404s and authorization failures remain errors.
var ErrNoREADME = source.ErrNoREADME

var (
	repositoryID = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	commitID     = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

type Client struct {
	http  *githubhttp.Client
	token string
	pause source.SyncPause
}

// UsePause configures the process pause before requests start. OAuth clients
// are separate and do not use this background credential's pause.
func (c *Client) UsePause(pause source.SyncPause) { c.pause = pause }

func NewClient(baseURL, token string) *Client {
	return &Client{
		http:  githubhttp.NewClient(baseURL, githubhttp.NewHTTPClient(10*time.Second)),
		token: token,
	}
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
	response, err := c.http.Do(ctx, githubhttp.Request{
		Method: http.MethodGet, Path: path, Token: c.token, Version: version, Target: result, MaxBytes: maxBytes,
	})
	var limited *githubhttp.RateLimitError
	if errors.As(err, &limited) {
		if c.pause != nil {
			c.pause.Extend(limited.RetryAt)
		}
		return &RateLimitError{RetryAt: limited.RetryAt}
	}
	if err != nil {
		return err
	}
	if response.Status != http.StatusOK {
		return &httpStatusError{code: response.Status, location: response.Location}
	}
	return nil
}

type httpStatusError struct {
	code     int
	location string
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("GitHub returned HTTP %d", e.code)
}
