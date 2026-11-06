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

func (c *RedisTrendingCache) Load(ctx context.Context, period string) (TrendingResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	data, err := c.client.Get(ctx, officialTrendingPrefix+period).Bytes()
	if err != nil {
		return TrendingResponse{}, err
	}
	var result TrendingResponse
	err = json.Unmarshal(data, &result)
	return result, err
}

func (c *RedisTrendingCache) Save(ctx context.Context, period string, result TrendingResponse) error {
	payload, err := json.Marshal(result)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return c.client.Set(ctx, officialTrendingPrefix+period, payload, 0).Err()
}
