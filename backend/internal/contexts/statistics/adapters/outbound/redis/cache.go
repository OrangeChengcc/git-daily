package redis

import (
	"context"
	"encoding/json"
	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	statisticsCacheTTL     = 3 * time.Second
	statisticsCacheTimeout = 150 * time.Millisecond
)

type RedisCache struct {
	client redis.Cmdable
	prefix string
}

func NewRedisCache(client redis.Cmdable) *RedisCache {
	return &RedisCache{client: client, prefix: "gitdaily:stats:v1:"}
}

func (c *RedisCache) cacheKey() string { return c.prefix + "totals" }

func (c *RedisCache) Get(ctx context.Context) (getstatistics.Totals, bool) {
	if c.client == nil {
		return getstatistics.Totals{}, false
	}
	cacheCtx, cancel := context.WithTimeout(ctx, statisticsCacheTimeout)
	defer cancel()
	value, err := c.client.Get(cacheCtx, c.cacheKey()).Result()
	if err != nil {
		return getstatistics.Totals{}, false
	}
	var cached totalsCacheRecord
	if err := json.Unmarshal([]byte(value), &cached); err != nil || cached.TotalVisits == nil || cached.TotalRegisteredUsers == nil || *cached.TotalVisits < 0 || *cached.TotalRegisteredUsers < 0 {
		return getstatistics.Totals{}, false
	}
	return getstatistics.Totals{TotalVisits: *cached.TotalVisits, TotalRegisteredUsers: *cached.TotalRegisteredUsers}, true
}

func (c *RedisCache) Set(ctx context.Context, totals getstatistics.Totals) {
	if c.client == nil {
		return
	}
	value, err := json.Marshal(totalsToCache(totals))
	if err != nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(ctx, statisticsCacheTimeout)
	defer cancel()
	_ = c.client.Set(cacheCtx, c.cacheKey(), value, statisticsCacheTTL).Err()
}

type totalsCacheRecord struct {
	TotalVisits          *int64 `json:"totalVisits"`
	TotalRegisteredUsers *int64 `json:"totalRegisteredUsers"`
}

func totalsToCache(value getstatistics.Totals) totalsCacheRecord {
	return totalsCacheRecord{TotalVisits: &value.TotalVisits, TotalRegisteredUsers: &value.TotalRegisteredUsers}
}
