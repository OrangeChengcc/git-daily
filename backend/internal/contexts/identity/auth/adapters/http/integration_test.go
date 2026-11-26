package http

import (
	"context"
	"encoding/json"
	"fmt"
	postgres "gitdaily/api/internal/contexts/identity/auth/adapters/postgres"
	moduleredis "gitdaily/api/internal/contexts/identity/auth/adapters/redis"
	upstream "gitdaily/api/internal/contexts/identity/auth/adapters/upstream"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
)

func TestPostgresRedisOAuthIntegration(t *testing.T) {
	databaseURL, redisAddr := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_ADDR")
	if databaseURL == "" || redisAddr == "" {
		t.Skip("set TEST_DATABASE_URL and TEST_REDIS_ADDR; test uses an isolated schema and Redis key prefix")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("gitdaily_auth_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDB(*config.ConnConfig)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{Addr: redisAddr, Password: os.Getenv("TEST_REDIS_PASSWORD"), ReadTimeout: time.Second, WriteTimeout: time.Second})
	defer client.Close()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	prefix := "gitdaily:auth:test:" + schema + ":"
	store := moduleredis.NewRedisStore(client).WithPrefix(prefix)
	repo := postgres.NewRepository(testutil.GORM(t, pool))
	profile := application.Profile{ID: 123, Login: "octocat"}
	user, err := repo.Upsert(ctx, profile)
	if err != nil || user.ID == "" || user.DisplayName != nil || user.AvatarURL != nil {
		t.Fatal("create user", user, err)
	}
	profile.Login = "renamed-octocat"
	displayName := "The Octocat"
	profile.Name = &displayName
	updated, err := repo.Upsert(ctx, profile)
	if err != nil || updated.ID != user.ID || updated.GitHubLogin != profile.Login || updated.DisplayName == nil || *updated.DisplayName != displayName || !updated.CreatedAt.Equal(user.CreatedAt) {
		t.Fatal("stable GitHub identity changed after rename", updated, err)
	}
	found, err := repo.Get(ctx, user.ID)
	if err != nil || found.ID != user.ID || !found.LastLoginAt.Equal(updated.LastLoginAt) {
		t.Fatal("get user", found, err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate users", count, err)
	}
	if _, err := repo.Get(ctx, "invalid-id"); err != application.ErrNotFound {
		t.Fatal("invalid UUID must not reach PostgreSQL", err)
	}

	state, browser := application.RandomToken(), application.RandomToken()
	flowKey := prefix + "flow:" + moduleredis.Digest(state+":"+browser)
	defer client.Del(ctx, flowKey)
	flow := application.Flow{Verifier: application.RandomToken(), ReturnTo: "/trending"}
	if err := store.SaveFlow(ctx, state, browser, flow); err != nil {
		t.Fatal(err)
	}
	if ttl := client.TTL(ctx, flowKey).Val(); ttl <= 0 || ttl > application.FlowTTL {
		t.Fatal("flow TTL", ttl)
	}
	if _, err := store.ConsumeFlow(ctx, state, application.RandomToken()); err != application.ErrNotFound {
		t.Fatal("wrong browser accepted", err)
	}
	if got, err := store.ConsumeFlow(ctx, state, browser); err != nil || got != flow {
		t.Fatal("flow round trip", got, err)
	}
	if _, err := store.ConsumeFlow(ctx, state, browser); err != application.ErrNotFound {
		t.Fatal("flow replay accepted", err)
	}
	if err := store.SaveFlow(ctx, state, browser, flow); err != nil {
		t.Fatal(err)
	}
	client.Expire(ctx, flowKey, -time.Second)
	if _, err := store.ConsumeFlow(ctx, state, browser); err != application.ErrNotFound {
		t.Fatal("expired flow accepted", err)
	}

	// Exercise the real token client, PostgreSQL repository, Redis store, and HTTP handlers together.
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			if r.ParseForm() != nil || !application.ValidToken(r.Form.Get("code_verifier")) || r.Form.Get("client_secret") != "test-secret" {
				t.Error("invalid token exchange")
			}
			_, _ = w.Write([]byte(`{"access_token":"test-access-token","token_type":"bearer","scope":"public_repo"}`))
			return
		}
		if r.URL.Path != "/user" || r.Header.Get("Authorization") != "Bearer test-access-token" {
			t.Error("unexpected user request")
		}
		_ = json.NewEncoder(w).Encode(profile)
	}))
	defer github.Close()
	oauth, err := upstream.NewGitHubOAuth("test-client", "test-secret", "http://127.0.0.1:8766/api/auth/github/callback", "")
	if err != nil {
		t.Fatal(err)
	}
	oauth.WithEndpoints(github.URL+"/token", github.URL+"/user")
	h := NewHandler(application.NewService(repo, store, oauth, nil, time.Hour), Options{AppBaseURL: "http://127.0.0.1:8766", SessionTTL: time.Hour, Enabled: true})
	start := request(h.Routes(), "GET", "/github?return_to=%2Ftrending")
	authorize, err := url.Parse(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	binding := start.Result().Cookies()[0]
	callback := request(h.Routes(), "GET", "/github/callback?state="+authorize.Query().Get("state")+"&code=test-code", binding)
	cookie := sessionCookie(t, h, callback)
	sessionKey := prefix + "session:" + moduleredis.Digest(cookie.Value)
	defer client.Del(ctx, sessionKey)
	if strings.Contains(sessionKey, cookie.Value) {
		t.Fatal("raw token used in Redis key")
	}
	if ttl := client.TTL(ctx, sessionKey).Val(); ttl <= 0 || ttl > time.Hour {
		t.Fatal("session TTL", ttl)
	}
	raw := client.Get(ctx, sessionKey).Val()
	if strings.Contains(raw, "test-access-token") || strings.Contains(raw, cookie.Value) || !strings.Contains(raw, user.ID) {
		t.Fatal("session data leaked tokens or lost user")
	}
	me := request(h.Routes(), "GET", "/me", cookie)
	if me.Code != 200 || !strings.Contains(me.Body.String(), `"githubLogin":"renamed-octocat"`) {
		t.Fatal("authenticated request", me.Body.String())
	}
	r := httptest.NewRequest("POST", "/logout", nil)
	r.Header.Set("Origin", h.options.AppBaseURL)
	r.AddCookie(cookie)
	logout := httptest.NewRecorder()
	h.Routes().ServeHTTP(logout, r)
	if logout.Code != 204 {
		t.Fatal("logout failed", logout.Code)
	}
	if _, err := store.GetSession(ctx, cookie.Value); err != application.ErrNotFound {
		t.Fatal("session not revoked", err)
	}
	if err := store.SaveSession(ctx, cookie.Value, application.Session{UserID: user.ID, ExpiresAt: time.Now().Add(time.Hour)}, time.Hour); err != nil {
		t.Fatal(err)
	}
	client.Expire(ctx, sessionKey, -time.Second)
	if _, err := store.GetSession(ctx, cookie.Value); err != application.ErrNotFound {
		t.Fatal("expired session accepted", err)
	}
	// The additive migration is reversible without affecting project tables.
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
}
