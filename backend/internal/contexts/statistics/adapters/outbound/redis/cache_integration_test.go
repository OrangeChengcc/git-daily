package redis

import (
	"context"
	"fmt"
	postgres "gitdaily/api/internal/contexts/statistics/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
	"gitdaily/api/internal/contexts/statistics/application/recordvisit"
	"gitdaily/api/internal/testutil"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestStatisticsCacheIntegration(t *testing.T) {
	if os.Getenv("TEST_REDIS_ADDR") == "" {
		t.Skip("set TEST_REDIS_ADDR; test uses an isolated Redis key prefix")
	}
	ctx, pool, provider := statisticsDatabase(t)
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR"), Password: os.Getenv("TEST_REDIS_PASSWORD")})
	t.Cleanup(func() { _ = client.Close() })
	repo := postgres.NewRepository(testutil.GORM(t, pool))
	prefix := fmt.Sprintf("gitdaily:test:statistics:cache:%d:", time.Now().UnixNano())
	deduplicator := NewRedisDeduplicator(client)
	deduplicator.prefix = prefix + "visit:"
	cache := NewRedisCache(client)
	cache.prefix = prefix
	get := getstatistics.New(repo, cache)
	service := recordvisit.New(repo, deduplicator, get)
	const visitID = "00000000-0000-4000-8000-000000000001"
	t.Cleanup(func() {
		_ = client.Del(ctx, cache.cacheKey(), deduplicator.prefix+visitID, deduplicator.prefix+"index").Err()
	})
	if _, err := get.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if ttl := client.PTTL(ctx, cache.cacheKey()).Val(); ttl <= 0 || ttl > statisticsCacheTTL {
		t.Fatal("cache must expire within three seconds", ttl)
	}

	// A cached read must work without being able to query the statistics table.
	if _, err := pool.Exec(ctx, "ALTER TABLE site_daily_statistics RENAME TO hidden_statistics"); err != nil {
		t.Fatal(err)
	}
	if totals, err := get.Execute(ctx); err != nil || totals != (getstatistics.Totals{}) {
		t.Fatal("cache hit queried PostgreSQL", totals, err)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE hidden_statistics RENAME TO site_daily_statistics"); err != nil {
		t.Fatal(err)
	}

	// A new visit must bypass the cached zero and refresh the public snapshot.
	want := getstatistics.Totals{TotalVisits: 1}
	if totals, err := service.Execute(ctx, visitID); err != nil || totals != want {
		t.Fatal("new visit did not return fresh totals", totals, err)
	}
	if totals, ok := cache.Get(ctx); !ok || totals != want {
		t.Fatal("write did not refresh cache", totals, ok)
	}

	// Repeated visits use the cache and still must not touch PostgreSQL.
	if _, err := pool.Exec(ctx, "ALTER TABLE site_daily_statistics RENAME TO hidden_statistics"); err != nil {
		t.Fatal(err)
	}
	if totals, err := service.Execute(ctx, visitID); err != nil || totals != want {
		t.Fatal("duplicate visit queried PostgreSQL", totals, err)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE hidden_statistics RENAME TO site_daily_statistics"); err != nil {
		t.Fatal(err)
	}
	if err := client.PExpire(ctx, cache.cacheKey(), -time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE site_daily_statistics SET new_registrations = 1"); err != nil {
		t.Fatal(err)
	}
	want.TotalRegisteredUsers = 1
	if totals, err := get.Execute(ctx); err != nil || totals != want {
		t.Fatal("expired cache did not reload PostgreSQL", totals, err)
	}
	for _, invalid := range []string{"not-json", "{}", "null", `{"totalVisits":-1,"totalRegisteredUsers":1}`} {
		if err := client.Set(ctx, cache.cacheKey(), invalid, statisticsCacheTTL).Err(); err != nil {
			t.Fatal(err)
		}
		if totals, err := get.Execute(ctx); err != nil || totals != want {
			t.Fatal("invalid cache must fall back to PostgreSQL", invalid, totals, err)
		}
	}
	for _, redisClient := range []redis.Cmdable{nil, unavailableCacheClient(client), failedCacheWriteClient{Cmdable: client}} {
		if err := client.Del(ctx, cache.cacheKey()).Err(); err != nil {
			t.Fatal(err)
		}
		fallbackRepo := postgres.NewRepository(testutil.GORM(t, pool))
		fallbackGet := getstatistics.New(fallbackRepo, NewRedisCache(redisClient))
		if totals, err := fallbackGet.Execute(ctx); err != nil || totals != want {
			t.Fatal("optional cache failure affected persisted reads", totals, err)
		}
	}
}

func unavailableCacheClient(client *redis.Client) *redis.Client {
	closed := redis.NewClient(client.Options())
	_ = closed.Close()
	return closed
}

type failedCacheWriteClient struct{ redis.Cmdable }

func (failedCacheWriteClient) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	cmd := redis.NewStatusCmd(ctx)
	cmd.SetErr(fmt.Errorf("cache write unavailable"))
	return cmd
}

func TestVisitDeduplicationCapacityAndExpiry(t *testing.T) {
	if os.Getenv("TEST_REDIS_ADDR") == "" {
		t.Skip("uses an isolated prefix; set TEST_REDIS_ADDR")
	}
	client := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR"), Password: os.Getenv("TEST_REDIS_PASSWORD")})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	d := NewRedisDeduplicator(client)
	d.prefix = fmt.Sprintf("gitdaily:test:visit-cap:%d:", time.Now().UnixNano())
	const id = "00000000-0000-4000-8000-000000000001"
	t.Cleanup(func() { client.Del(ctx, d.prefix+"index", d.prefix+id) })
	_, err := client.Eval(ctx, `local now=tonumber(redis.call('TIME')[1]);for i=1,50000 do redis.call('ZADD',KEYS[1],now+86400,'placeholder:'..i);end;return 1`, []string{d.prefix + "index"}).Result()
	if err != nil {
		t.Fatal(err)
	}
	if _, accepted, err := d.Acquire(ctx, id); err == nil || accepted {
		t.Fatal("dedup accepted over capacity", accepted, err)
	}
	client.Del(ctx, d.prefix+"index")
	claim, accepted, err := d.Acquire(ctx, id)
	if err != nil || !accepted {
		t.Fatal("capacity recovery failed", err)
	}
	if _, accepted, err := d.Acquire(ctx, id); err != nil || accepted {
		t.Fatal("retry not deduplicated", err)
	}
	if err := d.Release(ctx, recordvisit.VisitClaim{Key: claim.Key, Owner: "wrong-owner"}); err != nil {
		t.Fatal(err)
	}
	if client.Exists(ctx, claim.Key).Val() != 1 {
		t.Fatal("wrong owner released claim")
	}
	if err := d.Release(ctx, claim); err != nil {
		t.Fatal(err)
	}
	if client.ZCard(ctx, d.prefix+"index").Val() != 0 || client.Exists(ctx, claim.Key).Val() != 0 {
		t.Fatal("release leaked capacity")
	}
}
