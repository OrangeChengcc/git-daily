package auth

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func loginLimitRedis(t *testing.T) (context.Context, *RedisStore) {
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
	store.prefix = "gitdaily:test:login-limit:" + randomToken() + ":"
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

func TestRedisLoginRateLimitIntegration(t *testing.T) {
	t.Run("http-flow-and-spoofed-headers", func(t *testing.T) {
		_, store := loginLimitRedis(t)
		_, _, users, oauth := testHandler()
		h := NewHandler(NewService(users, store, oauth, nil, time.Hour), Options{AppBaseURL: "http://127.0.0.1:8766", SessionTTL: time.Hour, Enabled: true})
		state, browser := begin(t, h, "/trending")
		for i := 1; i < 12; i++ {
			r := httptest.NewRequest("GET", "/github", nil)
			r.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i))
			w := httptest.NewRecorder()
			h.Routes().ServeHTTP(w, r)
			if i < 10 && w.Code != 302 || i >= 10 && w.Code != 429 {
				t.Fatal("HTTP login limit or proxy trust bypass", i, w.Code)
			}
		}
		w := request(h.Routes(), "GET", "/github/callback?code=test-code&state="+state, browser)
		if w.Code != 302 || oauth.calls != 1 || users.saves != 1 {
			t.Fatal("start limit prevented valid callback", w.Code)
		}
		sessionCookie(t, h, w)
	})
	t.Run("windows-and-independent-budgets", func(t *testing.T) {
		ctx, store := loginLimitRedis(t)
		for i := 0; i < 10; i++ {
			if retry, err := store.AllowLogin(ctx, "start", "198.51.100.2"); err != nil || retry != 0 {
				t.Fatal("normal start rejected", i, retry, err)
			}
		}
		key := store.prefix + "limit:{login-start}:ip:" + digest("198.51.100.2")
		if strings.Contains(key, "198.51.100.2") {
			t.Fatal("raw IP stored in key")
		}
		if ttl := store.client.PTTL(ctx, key).Val(); ttl <= 0 || ttl > time.Minute {
			t.Fatal("missing expiry", ttl)
		}
		if err := store.client.PExpire(ctx, key, 15*time.Second).Err(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			if retry, err := store.AllowLogin(ctx, "start", "198.51.100.2"); err != nil || retry <= 0 || retry > 15*time.Second {
				t.Fatal("rejection missing or extended the window", retry, err)
			}
		}
		if retry, err := store.AllowLogin(ctx, "start", "198.51.100.3"); err != nil || retry != 0 {
			t.Fatal("different IP blocked", retry, err)
		}
		for i := 0; i < 30; i++ {
			if retry, err := store.AllowLogin(ctx, "callback", "198.51.100.2"); err != nil || retry != 0 {
				t.Fatal("start budget affected callback", i, retry, err)
			}
		}
		if retry, err := store.AllowLogin(ctx, "callback", "198.51.100.2"); err != nil || retry <= 0 {
			t.Fatal("callback cap not enforced", retry, err)
		}
		if err := store.client.PExpire(ctx, key, -time.Second).Err(); err != nil {
			t.Fatal(err)
		}
		if retry, err := store.AllowLogin(ctx, "start", "198.51.100.2"); err != nil || retry != 0 {
			t.Fatal("expired window did not reopen", retry, err)
		}
	})
	for _, tc := range []struct {
		bucket string
		limit  int
	}{{"start", 100}, {"callback", 300}} {
		t.Run("global-"+tc.bucket, func(t *testing.T) {
			ctx, store := loginLimitRedis(t)
			for i := 0; i < tc.limit; i++ {
				if retry, err := store.AllowLogin(ctx, tc.bucket, fmt.Sprint(i)); err != nil || retry != 0 {
					t.Fatal("global cap applied early", i, retry, err)
				}
			}
			for i := tc.limit; i < tc.limit+10; i++ {
				if retry, err := store.AllowLogin(ctx, tc.bucket, fmt.Sprint(i)); err != nil || retry <= 0 {
					t.Fatal("rotating IP bypassed global cap", retry, err)
				}
				key := store.prefix + "limit:{login-" + tc.bucket + "}:ip:" + digest(fmt.Sprint(i))
				if n := store.client.Exists(ctx, key).Val(); n != 0 {
					t.Fatal("global rejection created an identity key")
				}
			}
		})
	}
	t.Run("concurrent-shared-instances", func(t *testing.T) {
		ctx, store := loginLimitRedis(t)
		other := NewRedisStore(store.client)
		other.prefix = store.prefix
		var accepted atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 80; i++ {
			wg.Go(func() {
				s := store
				if i%2 == 0 {
					s = other
				}
				retry, err := s.AllowLogin(ctx, "start", "198.51.100.2")
				if err != nil {
					t.Error(err)
				} else if retry == 0 {
					accepted.Add(1)
				}
			})
		}
		wg.Wait()
		if got := accepted.Load(); got != 10 {
			t.Fatal("concurrent requests exceeded shared cap", got)
		}
	})
}
