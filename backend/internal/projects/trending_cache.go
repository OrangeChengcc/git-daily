package projects

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

const officialTrendingPrefix = "gitdaily:trending:official:v3:"

type RedisTrendingCache struct{ client *redis.Client }

func NewTrendingCache(client *redis.Client) *RedisTrendingCache {
	return &RedisTrendingCache{client: client}
}

func (c *RedisTrendingCache) Load(ctx context.Context, period string) (TrendingResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	data, err := c.client.Get(ctx, officialTrendingPrefix+period).Bytes()
	if err != nil {
		return TrendingResult{}, err
	}
	var result trendingCacheRecord
	err = json.Unmarshal(data, &result)
	return result.result(), err
}

func (c *RedisTrendingCache) Save(ctx context.Context, period string, result TrendingResult) error {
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

func trendingToCache(value TrendingResult) trendingCacheRecord {
	var items []trendingProjectCacheRecord
	if value.Projects != nil {
		items = make([]trendingProjectCacheRecord, len(value.Projects))
		for i, p := range value.Projects {
			items[i] = trendingProjectCacheRecord{projectCacheRecord: projectToCache(p.Project), Growth: p.Growth, CalculatedAt: p.CalculatedAt}
		}
	}
	return trendingCacheRecord{Projects: items, Period: value.Period, Page: value.Page, PageSize: value.PageSize, Total: value.Total, Unavailable: value.Unavailable, UpdatedAt: value.UpdatedAt}
}

func (value trendingCacheRecord) result() TrendingResult {
	var items []TrendingProject
	if value.Projects != nil {
		items = make([]TrendingProject, len(value.Projects))
		for i, p := range value.Projects {
			items[i] = TrendingProject{Project: projectFromCache(p.projectCacheRecord), Growth: p.Growth, CalculatedAt: p.CalculatedAt}
		}
	}
	return TrendingResult{Projects: items, Period: value.Period, Page: value.Page, PageSize: value.PageSize, Total: value.Total, Unavailable: value.Unavailable, UpdatedAt: value.UpdatedAt}
}
