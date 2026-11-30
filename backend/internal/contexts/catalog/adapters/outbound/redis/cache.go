package redis

import (
	"context"
	"encoding/json"
	"errors"
	application "gitdaily/api/internal/contexts/catalog/application"
	"gitdaily/api/internal/contexts/catalog/application/queries/listprojects"
	"time"

	"github.com/redis/go-redis/v9"
)

const cachePrefix = "gitdaily:projects:v7:"

type Cache struct {
	client *redis.Client
	ttl    time.Duration
	prefix string
}

func NewCache(client *redis.Client, ttl time.Duration) *Cache {
	return &Cache{client: client, ttl: ttl, prefix: cachePrefix}
}

// Revisioned keys prevent a slow in-flight DB read from restoring an invalidated cache.
func (c *Cache) Get(ctx context.Context) (listprojects.Result, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	revision, err := c.client.Get(ctx, c.prefix+"revision").Result()
	if err == redis.Nil {
		revision = "0"
	} else if err != nil {
		return listprojects.Result{}, "", err
	}
	data, err := c.client.Get(ctx, c.prefix+revision).Bytes()
	if err != nil {
		return listprojects.Result{}, revision, err
	}
	var result listCacheRecord
	err = json.Unmarshal(data, &result)
	if err == nil && (result.Projects == nil) {
		err = errors.New("invalid project cache payload")
	}
	return result.result(), revision, err
}

func (c *Cache) Set(ctx context.Context, result listprojects.Result, revision string) error {
	if revision == "" {
		return nil
	}
	data, err := json.Marshal(listToCache(result))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	return c.client.Set(ctx, c.prefix+revision, data, c.ttl).Err()
}

func (c *Cache) Invalidate(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	return c.client.Incr(ctx, c.prefix+"revision").Err()
}

type listCacheRecord struct {
	Projects    []projectCacheRecord `json:"projects"`
	Unavailable bool                 `json:"unavailable"`
}

func listToCache(value listprojects.Result) listCacheRecord {
	var items []projectCacheRecord
	if value.Projects != nil {
		items = make([]projectCacheRecord, len(value.Projects))
		for i, p := range value.Projects {
			items[i] = projectToCache(p)
		}
	}
	return listCacheRecord{Projects: items, Unavailable: value.Unavailable}
}

func (value listCacheRecord) result() listprojects.Result {
	var items []application.Project
	if value.Projects != nil {
		items = make([]application.Project, len(value.Projects))
		for i, p := range value.Projects {
			items[i] = projectFromCache(p)
		}
	}
	return listprojects.Result{Projects: items, Unavailable: value.Unavailable}
}

type ownerCacheRecord struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatarUrl"`
}

type projectCacheRecord struct {
	Owner             *ownerCacheRecord `json:"owner,omitempty"`
	License           *string           `json:"license,omitempty"`
	GitHubID          *int64            `json:"githubId,omitempty"`
	GitHubName        *string           `json:"githubName,omitempty"`
	FullName          *string           `json:"fullName,omitempty"`
	HTMLURL           *string           `json:"htmlUrl,omitempty"`
	SubscribersCount  *int64            `json:"subscribersCount,omitempty"`
	Disabled          bool              `json:"disabled"`
	Visibility        *string           `json:"visibility,omitempty"`
	Fork              bool              `json:"fork"`
	IsTemplate        bool              `json:"isTemplate"`
	CloneURL          *string           `json:"cloneUrl,omitempty"`
	SSHURL            *string           `json:"sshUrl,omitempty"`
	ID                string            `json:"id"`
	Description       string            `json:"description"`
	Language          string            `json:"language"`
	Stars             *int64            `json:"stars"`
	Forks             *int64            `json:"forks,omitempty"`
	GitHubDescription *string           `json:"githubDescription,omitempty"`
	CreatedAt         *time.Time        `json:"createdAt,omitempty"`
	UpdatedAt         *time.Time        `json:"updatedAt,omitempty"`
	PushedAt          *time.Time        `json:"pushedAt,omitempty"`
	OpenIssues        *int64            `json:"openIssues,omitempty"`
	DefaultBranch     string            `json:"defaultBranch,omitempty"`
	Topics            []string          `json:"topics"`
	Homepage          *string           `json:"homepage,omitempty"`
	Archived          bool              `json:"archived"`
	DataAvailable     bool              `json:"dataAvailable"`
	SyncedAt          *time.Time        `json:"syncedAt,omitempty"`
}

func projectToCache(p application.Project) projectCacheRecord {
	result := projectCacheRecord{
		License:           p.License,
		GitHubID:          p.GitHubID,
		GitHubName:        p.GitHubName,
		FullName:          p.FullName,
		HTMLURL:           p.HTMLURL,
		SubscribersCount:  p.SubscribersCount,
		Disabled:          p.Disabled,
		Visibility:        p.Visibility,
		Fork:              p.Fork,
		IsTemplate:        p.IsTemplate,
		CloneURL:          p.CloneURL,
		SSHURL:            p.SSHURL,
		ID:                p.ID,
		Description:       p.Description,
		Language:          p.Language,
		Stars:             p.Stars,
		Forks:             p.Forks,
		GitHubDescription: p.GitHubDescription,
		CreatedAt:         p.CreatedAt,
		UpdatedAt:         p.UpdatedAt,
		PushedAt:          p.PushedAt,
		OpenIssues:        p.OpenIssues,
		DefaultBranch:     p.DefaultBranch,
		Topics:            p.Topics,
		Homepage:          p.Homepage,
		Archived:          p.Archived,
		DataAvailable:     p.DataAvailable,
		SyncedAt:          p.SyncedAt,
	}
	if p.Owner != nil {
		result.Owner = &ownerCacheRecord{Login: p.Owner.Login, AvatarURL: p.Owner.AvatarURL}
	}
	return result
}

func projectFromCache(p projectCacheRecord) application.Project {
	result := application.Project{
		License:           p.License,
		GitHubID:          p.GitHubID,
		GitHubName:        p.GitHubName,
		FullName:          p.FullName,
		HTMLURL:           p.HTMLURL,
		SubscribersCount:  p.SubscribersCount,
		Disabled:          p.Disabled,
		Visibility:        p.Visibility,
		Fork:              p.Fork,
		IsTemplate:        p.IsTemplate,
		CloneURL:          p.CloneURL,
		SSHURL:            p.SSHURL,
		ID:                p.ID,
		Description:       p.Description,
		Language:          p.Language,
		Stars:             p.Stars,
		Forks:             p.Forks,
		GitHubDescription: p.GitHubDescription,
		CreatedAt:         p.CreatedAt,
		UpdatedAt:         p.UpdatedAt,
		PushedAt:          p.PushedAt,
		OpenIssues:        p.OpenIssues,
		DefaultBranch:     p.DefaultBranch,
		Topics:            p.Topics,
		Homepage:          p.Homepage,
		Archived:          p.Archived,
		DataAvailable:     p.DataAvailable,
		SyncedAt:          p.SyncedAt,
	}
	if p.Owner != nil {
		result.Owner = &application.Owner{Login: p.Owner.Login, AvatarURL: p.Owner.AvatarURL}
	}
	return result
}

// WithPrefix selects a Redis key namespace before the cache is used.
func (c *Cache) WithPrefix(prefix string) *Cache { c.prefix = prefix; return c }
