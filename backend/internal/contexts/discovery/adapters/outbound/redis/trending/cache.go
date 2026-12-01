package redis

import (
	"context"
	"encoding/json"
	"gitdaily/api/internal/contexts/discovery/application/queries/listtrending"
	"time"

	"github.com/redis/go-redis/v9"
)

const officialTrendingPrefix = "gitdaily:trending:official:v3:"

type RedisTrendingCache struct{ client *redis.Client }

func NewTrendingCache(client *redis.Client) *RedisTrendingCache {
	return &RedisTrendingCache{client: client}
}

func (c *RedisTrendingCache) Load(ctx context.Context, period string) (listtrending.TrendingResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	data, err := c.client.Get(ctx, officialTrendingPrefix+period).Bytes()
	if err != nil {
		return listtrending.TrendingResult{}, err
	}
	var result trendingCacheRecord
	err = json.Unmarshal(data, &result)
	return result.result(), err
}

func (c *RedisTrendingCache) Save(ctx context.Context, period string, result listtrending.TrendingResult) error {
	payload, err := json.Marshal(trendingToCache(result))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return c.client.Set(ctx, officialTrendingPrefix+period, payload, 0).Err()
}

func (c *RedisTrendingCache) Invalidate(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return c.client.Del(ctx,
		officialTrendingPrefix+"daily",
		officialTrendingPrefix+"weekly",
		officialTrendingPrefix+"monthly",
	).Err()
}

type trendingProjectCacheRecord struct {
	projectCacheRecord
	Growth       int64     `json:"growth"`
	CalculatedAt time.Time `json:"calculatedAt"`
}

type trendingCacheRecord struct {
	Projects    []trendingProjectCacheRecord `json:"projects"`
	Period      string                       `json:"period"`
	Page        int                          `json:"page"`
	PageSize    int                          `json:"pageSize"`
	Total       int                          `json:"total"`
	Unavailable bool                         `json:"unavailable"`
	UpdatedAt   *time.Time                   `json:"updatedAt"`
}

func trendingToCache(value listtrending.TrendingResult) trendingCacheRecord {
	var items []trendingProjectCacheRecord
	if value.Projects != nil {
		items = make([]trendingProjectCacheRecord, len(value.Projects))
		for i, p := range value.Projects {
			items[i] = trendingProjectCacheRecord{projectCacheRecord: projectToCache(p.Project), Growth: p.Growth, CalculatedAt: p.CalculatedAt}
		}
	}
	return trendingCacheRecord{Projects: items, Period: value.Period, Page: value.Page, PageSize: value.PageSize, Total: value.Total, Unavailable: value.Unavailable, UpdatedAt: value.UpdatedAt}
}

func (value trendingCacheRecord) result() listtrending.TrendingResult {
	var items []listtrending.TrendingProject
	if value.Projects != nil {
		items = make([]listtrending.TrendingProject, len(value.Projects))
		for i, p := range value.Projects {
			items[i] = listtrending.TrendingProject{Project: projectFromCache(p.projectCacheRecord), Growth: p.Growth, CalculatedAt: p.CalculatedAt}
		}
	}
	return listtrending.TrendingResult{Projects: items, Period: value.Period, Page: value.Page, PageSize: value.PageSize, Total: value.Total, Unavailable: value.Unavailable, UpdatedAt: value.UpdatedAt}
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

func projectToCache(p listtrending.Project) projectCacheRecord {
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

func projectFromCache(p projectCacheRecord) listtrending.Project {
	result := listtrending.Project{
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
		result.Owner = &listtrending.Owner{Login: p.Owner.Login, AvatarURL: p.Owner.AvatarURL}
	}
	return result
}
