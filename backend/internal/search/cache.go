package search

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct{ client *redis.Client }

func NewCache(client *redis.Client) *Cache { return &Cache{client: client} }
func (c *Cache) Get(ctx context.Context, key string) ([]float32, bool) {
	if c.client == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	data, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var v []float32
	if json.Unmarshal(data, &v) != nil || !validVector(v) {
		return nil, false
	}
	return v, true
}

func (c *Cache) Set(ctx context.Context, key string, v []float32) {
	if c.client == nil {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	_ = c.client.Set(ctx, key, data, 24*time.Hour).Err()
}
