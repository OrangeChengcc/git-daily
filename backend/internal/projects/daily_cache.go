package projects

import (
	"context"
	"encoding/json"
	"errors"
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
	return &RedisDailyCache{client: client, prefix: "gitdaily:daily:v1:", ttl: ttl, negativeTTL: negativeTTL}
}

// WithPrefix is used by isolated tests to avoid the running application cache.
func (c *RedisDailyCache) WithPrefix(prefix string) *RedisDailyCache {
	c.prefix = prefix
	return c
}

func (c *RedisDailyCache) Get(ctx context.Context, date string) (DailyResult, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	revision, err := c.client.Get(ctx, c.prefix+date+":revision").Result()
	if err == redis.Nil {
		revision = "0"
	} else if err != nil {
		return DailyResult{}, "", err
	}
	data, err := c.client.Get(ctx, c.prefix+date+":"+revision).Bytes()
	if err != nil {
		return DailyResult{}, revision, err
	}
	var record dailyCacheRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return DailyResult{}, revision, err
	}
	if record.Date != date || record.Projects == nil {
		return DailyResult{}, revision, errors.New("invalid daily recommendation cache")
	}
	result := DailyResult{Date: date, Projects: make([]Project, 0, len(record.Projects)), Unavailable: record.Unavailable}
	seen := make(map[string]bool, len(record.Projects))
	for _, project := range record.Projects {
		if project.ID == "" || seen[project.ID] {
			return DailyResult{}, revision, errors.New("invalid daily recommendation cache identity")
		}
		seen[project.ID] = true
		result.Projects = append(result.Projects, projectFromCache(project))
	}
	return result, revision, nil
}

func (c *RedisDailyCache) Set(ctx context.Context, result DailyResult, revision string) error {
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
