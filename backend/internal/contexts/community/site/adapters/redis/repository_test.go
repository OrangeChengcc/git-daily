package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/github"
	modulehttp "gitdaily/api/internal/contexts/community/site/adapters/http"
	application "gitdaily/api/internal/contexts/community/site/application"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type fakeSource struct {
	err   error
	calls int
}

func (f *fakeSource) GetRepository(_ context.Context, repository string) (github.Repository, error) {
	if repository != application.RepositoryID {
		return github.Repository{}, fmt.Errorf("unexpected repository %s", repository)
	}
	f.calls++
	stars := int64(0) // Zero is a real count, not an absent value.
	return github.Repository{Stars: &stars}, f.err
}

func TestRepositoryConcurrentReadsShareRefresh(t *testing.T) {
	source := &fakeSource{}
	service := application.NewService(source, nil)
	var readers sync.WaitGroup
	for range 20 {
		readers.Go(func() {
			recorder := httptest.NewRecorder()
			testutil.HTTP(modulehttp.NewHandler(service).Get)(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/site/repository", nil))
			var result modulehttp.RepositoryResponse
			if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &result) != nil || result.Repository != application.RepositoryID || result.HTMLURL != application.RepositoryURL || result.Stars != 0 || result.Unavailable || result.UpdatedAt.IsZero() {
				t.Errorf("unexpected response: %d %s", recorder.Code, recorder.Body.String())
			}
		})
	}
	readers.Wait()
	if source.calls != 1 {
		t.Fatalf("GitHub calls = %d, want 1", source.calls)
	}
}

func TestRepositoryOutageAndRecovery(t *testing.T) {
	source := &fakeSource{}
	service := application.NewService(source, nil)
	now := time.Now()
	service.WithClock(func() time.Time { return now })
	first, err := service.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(application.RefreshInterval)
	source.err = errors.New("private upstream details")
	stale, err := service.Get(context.Background())
	if err != nil || !stale.Unavailable || stale.Stars != first.Stars || !stale.UpdatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("stale response = %+v, %v", stale, err)
	}
	_, _ = service.Get(context.Background())
	if source.calls != 2 {
		t.Fatal("failure cooldown did not prevent another GitHub call")
	}
	now = now.Add(time.Minute)
	source.err = nil
	recovered, err := service.Get(context.Background())
	if err != nil || recovered.Unavailable || !recovered.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("recovered response = %+v, %v", recovered, err)
	}
}

func TestRepositoryColdFailureAndRateLimit(t *testing.T) {
	now := time.Now()
	source := &fakeSource{err: &github.RateLimitError{RetryAt: now.Add(time.Hour)}}
	service := application.NewService(source, nil)
	service.WithClock(func() time.Time { return now })
	for range 2 {
		recorder := httptest.NewRecorder()
		testutil.HTTP(modulehttp.NewHandler(service).Get)(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		if recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected failure response: %d", recorder.Code)
		}
		now = now.Add(2 * time.Minute)
	}
	if source.calls != 1 {
		t.Fatal("GitHub rate-limit reset was ignored")
	}
}

func TestRepositoryInvalidationKeepsLastGoodCount(t *testing.T) {
	source := &fakeSource{}
	service := application.NewService(source, nil)
	first, err := service.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Invalidate(context.Background()); err != nil {
		t.Fatal(err)
	}
	source.err = errors.New("GitHub unavailable")
	stale, err := service.Get(context.Background())
	if err != nil || !stale.Unavailable || stale.Stars != first.Stars || !stale.UpdatedAt.Equal(first.UpdatedAt) || source.calls != 2 {
		t.Fatal("invalidation lost fallback or reused fresh count", stale, err, source.calls)
	}
}

func TestRepositoryRedisInvalidationAcrossInstances(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR; uses isolated keys")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("TEST_REDIS_PASSWORD")})
	defer client.Close()
	ctx := context.Background()
	key := fmt.Sprintf("gitdaily:test:site:star:%d", time.Now().UnixNano())
	defer client.Del(ctx, key, key+":revision")
	source := &fakeSource{}
	cacheA := NewCache(client)
	cacheA.key = key
	cacheB := NewCache(client)
	cacheB.key = key
	a, b := application.NewService(source, cacheA), application.NewService(source, cacheB)
	first, err := a.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get(ctx); err != nil || source.calls != 1 {
		t.Fatal("snapshot not shared", err)
	}
	if err := a.Invalidate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get(ctx); err != nil || source.calls != 2 {
		t.Fatal("other instance served invalidated memory", err, source.calls)
	}
	// An older in-flight request cannot make the old generation fresh again.
	cacheA.Save(ctx, first, "0")
	restarted := application.NewService(source, &Cache{client: client, key: key})
	if _, err := restarted.Get(ctx); err != nil || source.calls != 3 {
		t.Fatal("old generation accepted", err, source.calls)
	}
	if err := b.Invalidate(ctx); err != nil {
		t.Fatal(err)
	}
	source.err = errors.New("GitHub offline")
	restarted = application.NewService(source, &Cache{client: client, key: key})
	stale, err := restarted.Get(ctx)
	if err != nil || !stale.Unavailable || stale.Stars != first.Stars {
		t.Fatal("restart lost invalidated fallback", stale, err)
	}
}

func TestRepositoryRedisSnapshotSurvivesRestart(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR; uses an isolated Redis key")
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("TEST_REDIS_PASSWORD")})
	defer client.Close()
	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("gitdaily:test:site:%d", time.Now().UnixNano())
	defer client.Del(ctx, key)
	source := &fakeSource{}
	service := application.NewService(source, &Cache{client: client, key: key})
	first, err := service.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ttl := client.TTL(ctx, key).Val(); ttl != -1 {
		t.Fatalf("snapshot should persist, TTL = %s", ttl)
	}
	restarted := application.NewService(source, &Cache{client: client, key: key})
	if _, err := restarted.Get(ctx); err != nil || source.calls != 1 {
		t.Fatal("fresh shared snapshot was not reused", err)
	}
	source.err = errors.New("GitHub offline")
	restarted.WithClock(func() time.Time { return first.UpdatedAt.Add(application.RefreshInterval) })
	stale, err := restarted.Get(ctx)
	if err != nil || !stale.Unavailable || !stale.UpdatedAt.Equal(first.UpdatedAt) {
		t.Fatal("persisted stale snapshot was lost", stale, err)
	}
	_ = client.Set(ctx, key, `{"repository":"other/repo","stars":999}`, 0).Err()
	invalid := application.NewService(source, &Cache{client: client, key: key})
	if _, err := invalid.Get(ctx); err == nil {
		t.Fatal("invalid cache accepted")
	}
}
