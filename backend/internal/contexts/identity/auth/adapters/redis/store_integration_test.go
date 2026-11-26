package redis

import (
	"context"
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisSessionReplacementIntegration(t *testing.T) {
	ctx, store := sessionStoreRedis(t)
	previous, next := application.RandomToken(), application.RandomToken()
	old := application.Session{UserID: "old-user", ExpiresAt: time.Now().UTC().Add(time.Hour)}
	newSession := application.Session{UserID: "new-user", CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour)}
	if err := store.SaveSession(ctx, previous, old, time.Hour); err != nil {
		t.Fatal(err)
	}

	// Exercise a server-side SET failure, not just the Go TTL validation.
	keys := []string{store.prefix + "session:" + Digest(next), store.prefix + "session:" + Digest(previous)}
	if err := replaceSessionScript.Run(ctx, store.client, keys, `{}`, -1).Err(); err == nil {
		t.Fatal("Redis must reject a negative SET expiry")
	}
	if got, err := store.GetSession(ctx, previous); err != nil || got.UserID != old.UserID {
		t.Fatal("a failed SET must not delete the previous session", err)
	}
	if _, err := store.GetSession(ctx, next); !errors.Is(err, application.ErrNotFound) {
		t.Fatal("failed replacement left a new session", err)
	}
	if err := store.ReplaceSession(ctx, previous, next, newSession, 0); err == nil {
		t.Fatal("invalid replacement TTL was accepted")
	}
	if got, err := store.GetSession(ctx, previous); err != nil || got.UserID != old.UserID {
		t.Fatal("invalid replacement deleted the previous session", err)
	}

	if err := store.ReplaceSession(ctx, previous, next, newSession, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetSession(ctx, previous); !errors.Is(err, application.ErrNotFound) {
		t.Fatal("successful replacement retained previous session", err)
	}
	if got, err := store.GetSession(ctx, next); err != nil || got != newSession {
		t.Fatal("replacement did not save the new session", err)
	}
	if ttl := store.client.PTTL(ctx, keys[0]).Val(); ttl <= 0 || ttl > time.Hour {
		t.Fatal("new session has incorrect TTL", ttl)
	}
	for _, invalid := range []string{"", "malformed-cookie"} {
		if err := store.ReplaceSession(ctx, invalid, application.RandomToken(), newSession, time.Hour); err != nil {
			t.Fatal("first sign-in must work without a valid previous cookie", err)
		}
	}
}

func sessionStoreRedis(t *testing.T) (context.Context, *RedisStore) {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR; test uses an isolated Redis key prefix")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("TEST_REDIS_PASSWORD")})
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	store := NewRedisStore(client)
	store.prefix = "gitdaily:test:login-limit:" + application.RandomToken() + ":"
	t.Cleanup(func() {
		iter := client.Scan(ctx, 0, store.prefix+"*", 100).Iterator()
		for iter.Next(ctx) {
			if err := client.Del(ctx, iter.Val()).Err(); err != nil {
				t.Error(err)
			}
		}
		if err := iter.Err(); err != nil {
			t.Error(err)
		}
	})
	return ctx, store
}
