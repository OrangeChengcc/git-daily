package auth

import (
	"errors"
	"testing"
	"time"
)

func TestRedisSessionReplacementIntegration(t *testing.T) {
	ctx, store := loginLimitRedis(t)
	previous, next := randomToken(), randomToken()
	old := Session{UserID: "old-user", ExpiresAt: time.Now().UTC().Add(time.Hour)}
	newSession := Session{UserID: "new-user", CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour)}
	if err := store.SaveSession(ctx, previous, old, time.Hour); err != nil {
		t.Fatal(err)
	}

	// Exercise a server-side SET failure, not just the Go TTL validation.
	keys := []string{store.prefix + "session:" + digest(next), store.prefix + "session:" + digest(previous)}
	if err := replaceSessionScript.Run(ctx, store.client, keys, `{}`, -1).Err(); err == nil {
		t.Fatal("Redis must reject a negative SET expiry")
	}
	if got, err := store.GetSession(ctx, previous); err != nil || got.UserID != old.UserID {
		t.Fatal("a failed SET must not delete the previous session", err)
	}
	if _, err := store.GetSession(ctx, next); !errors.Is(err, ErrNotFound) {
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
	if _, err := store.GetSession(ctx, previous); !errors.Is(err, ErrNotFound) {
		t.Fatal("successful replacement retained previous session", err)
	}
	if got, err := store.GetSession(ctx, next); err != nil || got != newSession {
		t.Fatal("replacement did not save the new session", err)
	}
	if ttl := store.client.PTTL(ctx, keys[0]).Val(); ttl <= 0 || ttl > time.Hour {
		t.Fatal("new session has incorrect TTL", ttl)
	}
	for _, invalid := range []string{"", "malformed-cookie"} {
		if err := store.ReplaceSession(ctx, invalid, randomToken(), newSession, time.Hour); err != nil {
			t.Fatal("first sign-in must work without a valid previous cookie", err)
		}
	}
}
