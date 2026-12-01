package redis

import (
	"context"
	"errors"
	"fmt"
	listtop100 "gitdaily/api/internal/contexts/discovery/application/queries/listtop100"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func top100TestRedis(t *testing.T) (context.Context, *redis.Client, *RedisStore) {
	t.Helper()
	address := os.Getenv("TEST_REDIS_ADDR")
	if address == "" {
		t.Skip("set TEST_REDIS_ADDR; uses an isolated Redis key")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: address, Password: os.Getenv("TEST_REDIS_PASSWORD"), MaxRetries: -1})
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("gitdaily:test:top100:%d", time.Now().UnixNano())
	store := NewRedisStore(client).WithKey(key)
	t.Cleanup(func() {
		if err := client.Del(ctx, key).Err(); err != nil {
			t.Error(err)
		}
		_ = client.Close()
	})
	return ctx, client, store
}

func TestTop100RedisPersistenceAndFailedWrites(t *testing.T) {
	ctx, client, store := top100TestRedis(t)
	if _, err := store.Load(ctx); !errors.Is(err, listtop100.ErrNotFound) {
		t.Fatal("missing Redis key must mean unsynchronized", err)
	}
	board := boardFixture(time.Now().UTC())
	if err := store.Save(ctx, board); err != nil {
		t.Fatal(err)
	}
	if ttl := client.TTL(ctx, store.key).Val(); ttl != -1 {
		t.Fatal("ranking must survive seven days and failed refreshes", ttl)
	}
	// A new instance reads the persisted time and order, without project metadata.
	restarted := NewRedisStore(client).WithKey(store.key)
	got, err := restarted.Load(ctx)
	if err != nil || !reflect.DeepEqual(got.ProjectIDs, board.ProjectIDs) || !got.FetchedAt.Equal(board.FetchedAt) {
		t.Fatal("restart must retain complete ranking", got, err)
	}
	for _, kind := range []string{"short", "duplicate", "empty id", "missing time"} {
		invalid := boardFixture(board.FetchedAt.Add(time.Hour))
		switch kind {
		case "short":
			invalid.ProjectIDs = invalid.ProjectIDs[:99]
		case "duplicate":
			invalid.ProjectIDs[99] = invalid.ProjectIDs[0]
		case "empty id":
			invalid.ProjectIDs[0] = ""
		case "missing time":
			invalid.FetchedAt = time.Time{}
		}
		if err := store.Save(ctx, invalid); !errors.Is(err, listtop100.ErrInvalidBoard) {
			t.Fatal("invalid board must not replace current ranking", kind, err)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.Save(cancelled, boardFixture(board.FetchedAt.Add(time.Hour))); err == nil {
		t.Fatal("cancelled write must fail")
	}
	got, err = store.Load(ctx)
	if err != nil || !got.FetchedAt.Equal(board.FetchedAt) {
		t.Fatal("failed writes must preserve previous acquisition time", got, err)
	}
	closed := redis.NewClient(client.Options())
	_ = closed.Close()
	if _, err := NewRedisStore(closed).Load(ctx); err == nil || errors.Is(err, listtop100.ErrNotFound) {
		t.Fatal("Redis outage must not look like an empty ranking", err)
	}
	if err := client.Set(ctx, store.key, `{"projectIds":["only/one"],"fetchedAt":"2026-11-01T00:00:00Z"}`, 0).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(ctx); !errors.Is(err, listtop100.ErrInvalidBoard) {
		t.Fatal("corrupt Redis value must be rejected", err)
	}
	if err := client.Del(ctx, store.key).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(ctx); !errors.Is(err, listtop100.ErrNotFound) {
		t.Fatal("lost Redis data must trigger first-sync behavior", err)
	}
}

func TestTop100RedisAtomicReplacement(t *testing.T) {
	ctx, _, store := top100TestRedis(t)
	old := boardFixture(time.Now().UTC())
	next := boardFixture(old.FetchedAt.Add(7 * 24 * time.Hour))
	for i, j := 0, 99; i < j; i, j = i+1, j-1 {
		next.ProjectIDs[i], next.ProjectIDs[j] = next.ProjectIDs[j], next.ProjectIDs[i]
	}
	if err := store.Save(ctx, old); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 20; i++ {
			board := old
			if i%2 == 0 {
				board = next
			}
			if err := store.Save(ctx, board); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for i := 0; i < 40; i++ {
		board, err := store.Load(ctx)
		if err != nil {
			t.Error(err)
			break
		}
		expected := old
		if board.FetchedAt.Equal(next.FetchedAt) {
			expected = next
		}
		if !board.FetchedAt.Equal(expected.FetchedAt) || !reflect.DeepEqual(board.ProjectIDs, expected.ProjectIDs) {
			t.Error("reader observed mixed ranking and time", board)
			break
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
