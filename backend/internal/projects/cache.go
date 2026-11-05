package projects

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const cachePrefix = "gitdaily:projects:v5:"

type Cache struct {
	client *redis.Client
	ttl    time.Duration
	prefix string
}

func NewCache(client *redis.Client, ttl time.Duration) *Cache {
	return &Cache{client: client, ttl: ttl, prefix: cachePrefix}
}

// Revisioned keys prevent a slow in-flight DB read from restoring an invalidated cache.
func (c *Cache) Get(ctx context.Context) (ListResponse, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	revision, err := c.client.Get(ctx, c.prefix+"revision").Result()
	if err == redis.Nil {
		revision = "0"
	} else if err != nil {
		return ListResponse{}, "", err
	}
	data, err := c.client.Get(ctx, c.prefix+revision).Bytes()
	if err != nil {
		return ListResponse{}, revision, err
	}
	var result ListResponse
	err = json.Unmarshal(data, &result)
	if err == nil && (result.Projects == nil || result.Tags == nil || result.Categories == nil) {
		err = errors.New("invalid project cache payload")
	}
	return result, revision, err
}

func (c *Cache) Set(ctx context.Context, result ListResponse, revision string) error {
	if revision == "" {
		return nil
	}
	data, err := json.Marshal(result)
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
