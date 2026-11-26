package ratelimit

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestSharedAtomicQuotasAndBoundedIdentityKeys(t *testing.T) {
	if os.Getenv("TEST_REDIS_ADDR") == "" {
		t.Skip("uses an isolated Redis prefix; set TEST_REDIS_ADDR")
	}
	client := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR"), Password: os.Getenv("TEST_REDIS_PASSWORD")})
	t.Cleanup(func() { _ = client.Close() })
	limiter := New(client)
	limiter.prefix = fmt.Sprintf("gitdaily:test:limits:%d:", time.Now().UnixNano())
	ctx := context.Background()
	t.Cleanup(func() {
		keys, _ := client.Keys(ctx, limiter.prefix+"*").Result()
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
	})
	var accepted atomic.Int32
	var failed atomic.Int32
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() {
			retry, err := limiter.Allow(ctx, "test", fmt.Sprint(i), 100, 7, time.Minute)
			if err != nil {
				failed.Add(1)
			} else if retry == 0 {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if failed.Load() != 0 || accepted.Load() != 7 {
		t.Fatal("shared quota overspent", accepted.Load(), failed.Load())
	}
	keys, _ := client.Keys(ctx, limiter.prefix+"*").Result()
	if len(keys) != 8 {
		t.Fatal("global exhaustion allocated more identities", len(keys))
	}
	// A second adapter instance must see the same state.
	second := New(client)
	second.prefix = limiter.prefix
	if retry, err := second.Allow(ctx, "test", "new", 100, 7, time.Minute); err != nil || retry <= 0 {
		t.Fatal("quota is not shared", retry, err)
	}
	closed := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR")})
	closed.Close()
	limiter.client = closed
	if _, err := limiter.Allow(ctx, "test", "new", 100, 7, time.Minute); err == nil {
		t.Fatal("outage allowed requests")
	}
}
