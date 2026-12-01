package githubapi

import (
	"context"
	"errors"
	"fmt"
	source "gitdaily/api/internal/shared/github"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (c *Client) GetRepository(ctx context.Context, id string) (Repository, error) {
	if !source.RepositoryRef(id).Valid() {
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
	base, err := url.Parse(c.http.BaseURL() + "/")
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
	var repo wireRepository
	if err := c.getJSON(ctx, path, &repo, 2<<20); err != nil {
		return Repository{}, err
	}
	if repo.ID <= 0 || repo.Stars == nil || repo.Forks == nil || *repo.Stars < 0 || *repo.Forks < 0 || repo.OpenIssues < 0 || repo.Name == "" || !source.RepositoryRef(repo.FullName).Valid() || repo.HTMLURL == "" || repo.CloneURL == "" || repo.SSHURL == "" || repo.SubscribersCount == nil || *repo.SubscribersCount < 0 || !source.Visibility(repo.Visibility).Valid() || repo.CreatedAt.IsZero() || repo.UpdatedAt.IsZero() {
		return Repository{}, fmt.Errorf("incomplete GitHub repository data")
	}
	if repo.Topics == nil {
		repo.Topics = []string{}
	}
	return repo.repository(), nil
}
