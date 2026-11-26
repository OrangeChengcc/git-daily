package redis

import (
	"context"
	"fmt"
	application "gitdaily/api/internal/contexts/search/search/application"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestQueryVectorCacheEvictsAtCapacity(t *testing.T) {
	if os.Getenv("TEST_REDIS_ADDR") == "" {
		t.Skip("uses an isolated prefix; set TEST_REDIS_ADDR")
	}
	client := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR"), Password: os.Getenv("TEST_REDIS_PASSWORD")})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	prefix := fmt.Sprintf("gitdaily:test:query-cache:%d:", time.Now().UnixNano())
	t.Cleanup(func() {
		keys, _ := client.Keys(ctx, prefix+"*").Result()
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
	})
	cache := NewCache(client)
	cache.index = prefix + "index"
	// Seed small placeholders to exercise the actual 5,000-entry limit cheaply.
	_, err := client.Eval(ctx, `local now=tonumber(redis.call('TIME')[1]);for i=1,5000 do local key=ARGV[1]..i;redis.call('SET',key,'old','EX',86400);redis.call('ZADD',KEYS[1],now-5001+i,key);end;return 1`, []string{cache.index}, prefix).Result()
	if err != nil {
		t.Fatal(err)
	}
	key := prefix + "new"
	cache.Set(ctx, key, cacheTestVector(0))
	if count := client.ZCard(ctx, cache.index).Val(); count != 5000 {
		t.Fatal("vector capacity escaped", count)
	}
	if client.Exists(ctx, prefix+"1").Val() != 0 {
		t.Fatal("oldest vector not evicted")
	}
	if _, ok := cache.Get(ctx, key); !ok {
		t.Fatal("new vector was lost")
	}
	if ttl := client.TTL(ctx, key).Val(); ttl <= 0 || ttl > 24*time.Hour {
		t.Fatal("vector must expire", ttl)
	}
}

func cacheTestVector(axis int) []float32 {
	v := make([]float32, application.Dimensions)
	v[axis] = 1
	return v
}
