package redis

import (
	"context"
	"encoding/json"
	"errors"
	application "gitdaily/api/internal/contexts/discovery/daily/application"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisDailyCache struct {
	client      *redis.Client
	prefix      string
	ttl         time.Duration
	negativeTTL time.Duration
}

func NewDailyCache(client *redis.Client, ttl, negativeTTL time.Duration) *RedisDailyCache {
	return &RedisDailyCache{client: client, prefix: "gitdaily:daily:v2:", ttl: ttl, negativeTTL: negativeTTL}
}

// WithPrefix is used by isolated tests to avoid the running application cache.
func (c *RedisDailyCache) WithPrefix(prefix string) *RedisDailyCache {
	c.prefix = prefix
	return c
}

func (c *RedisDailyCache) Get(ctx context.Context, date string) (application.DailyResult, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	revision, err := c.client.Get(ctx, c.prefix+date+":revision").Result()
	if err == redis.Nil {
		revision = "0"
	} else if err != nil {
		return application.DailyResult{}, "", err
	}
	data, err := c.client.Get(ctx, c.prefix+date+":"+revision).Bytes()
	if err != nil {
		return application.DailyResult{}, revision, err
	}
	var record dailyCacheRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return application.DailyResult{}, revision, err
	}
	if record.Date != date || record.Projects == nil {
		return application.DailyResult{}, revision, errors.New("invalid daily recommendation cache")
	}
	result := application.DailyResult{Date: date, Projects: make([]application.Project, 0, len(record.Projects)), Unavailable: record.Unavailable}
	seen := make(map[string]bool, len(record.Projects))
	for _, project := range record.Projects {
		if project.ID == "" || seen[project.ID] {
			return application.DailyResult{}, revision, errors.New("invalid daily recommendation cache identity")
		}
		seen[project.ID] = true
		result.Projects = append(result.Projects, projectFromCache(project))
	}
	return result, revision, nil
}

func (c *RedisDailyCache) Set(ctx context.Context, result application.DailyResult, revision string) error {
	if revision == "" {
		return nil
	}
	record := dailyCacheRecord{Date: result.Date, Projects: make([]projectCacheRecord, 0, len(result.Projects)), Unavailable: result.Unavailable}
	for _, project := range result.Projects {
		record.Projects = append(record.Projects, projectToCache(project))
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	ttl := c.ttl
	if len(result.Projects) == 0 {
		ttl = c.negativeTTL
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	// A publication increments the revision; late old reads can only write an
	// obsolete, expiring key, never restore the active negative cache.
	return c.client.Set(ctx, c.prefix+result.Date+":"+revision, data, ttl).Err()
}

func (c *RedisDailyCache) Invalidate(ctx context.Context, date string) error {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	return c.client.Incr(ctx, c.prefix+date+":revision").Err()
}

type dailyCacheRecord struct {
	Date        string               `json:"date"`
	Projects    []projectCacheRecord `json:"projects"`
	Unavailable bool                 `json:"unavailable"`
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
