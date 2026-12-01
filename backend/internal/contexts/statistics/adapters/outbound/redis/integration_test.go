package redis

import (
	"context"
	"fmt"
	authdb "gitdaily/api/internal/contexts/auth/adapters/outbound/postgres"
	authapp "gitdaily/api/internal/contexts/auth/application/identity"

	postgres "gitdaily/api/internal/contexts/statistics/adapters/outbound/postgres"

	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
	"gitdaily/api/internal/contexts/statistics/application/recordvisit"
	"gitdaily/api/internal/testutil"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
)

func statisticsDatabase(t *testing.T) (context.Context, *pgxpool.Pool, *goose.Provider) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; test uses an isolated schema")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := pgx.Identifier{fmt.Sprintf("gitdaily_statistics_test_%d", time.Now().UnixNano())}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDB(*config.ConnConfig)
	t.Cleanup(func() { _ = sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	return ctx, pool, provider
}

func TestStatisticsPostgresRedisIntegration(t *testing.T) {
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
	prefix := fmt.Sprintf("gitdaily:test:statistics:%d:", time.Now().UnixNano())
	deduplicator := NewRedisDeduplicator(client)
	deduplicator.prefix = prefix + "visit:"
	cache := NewRedisCache(client)
	cache.prefix = prefix
	get := getstatistics.New(repo, cache)
	service := recordvisit.New(repo, deduplicator, get)
	t.Cleanup(func() {
		iter := client.Scan(ctx, 0, prefix+"*", 100).Iterator()
		for iter.Next(ctx) {
			if err := client.Del(ctx, iter.Val()).Err(); err != nil {
				t.Error(err)
			}
		}
		if err := iter.Err(); err != nil {
			t.Error(err)
		}
	})
	if totals, err := get.Execute(ctx); err != nil || totals != (getstatistics.Totals{}) {
		t.Fatal("initial totals", totals, err)
	}
	const duplicate = "c0a039b0-9454-4572-85c4-927fef5e59f5"
	var wg sync.WaitGroup
	errors := make(chan error, 40)
	for i := range 40 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := duplicate
			if i >= 20 {
				id = fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
			}
			if _, err := service.Execute(ctx, id); err != nil {
				errors <- err
			}
		}(i)
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	totals, err := repo.Get(ctx)
	if err != nil || totals.TotalVisits != 21 || totals.TotalRegisteredUsers != 0 {
		t.Fatal("concurrent counting or deduplication", totals, err)
	}
	var count int64
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM site_daily_statistics WHERE new_visits > 0").Scan(&count); err != nil || count != 1 {
		t.Fatal("visits must be aggregated into one day", count, err)
	}
	if ttl := client.TTL(ctx, deduplicator.prefix+strings.ToLower(duplicate)).Val(); ttl <= 23*time.Hour || ttl > visitDedupTTL {
		t.Fatal("visit UUID must expire within 24 hours", ttl)
	}
	if totals, err := service.Execute(ctx, strings.ToUpper(duplicate)); err != nil || totals.TotalVisits != 21 {
		t.Fatal("UUID casing bypassed deduplication", totals, err)
	}
	users := authdb.NewRepository(testutil.GORM(t, pool))
	for range 3 {
		if user, err := users.Upsert(ctx, authapp.Profile{ID: 123, Login: "octocat"}); err != nil || user.RegistrationNumber != 1 {
			t.Fatal("registration", user, err)
		}
	}
	// Registrations remain transactional in PostgreSQL; public reads can lag
	// until the short totals cache expires.
	if err := client.PExpire(ctx, cache.cacheKey(), -time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	totals, err = get.Execute(ctx)
	if err != nil || totals.TotalVisits != 21 || totals.TotalRegisteredUsers != 1 {
		t.Fatal("repeat login changed total", totals, err)
	}
	// A definitive database rejection releases the Redis claim so a retry can succeed.
	if _, err := pool.Exec(ctx, "ALTER TABLE site_daily_statistics ADD CONSTRAINT test_visit_limit CHECK (new_visits <= 21)"); err != nil {
		t.Fatal(err)
	}
	const retry = "84ba0ab5-8817-44ed-85fd-3db46910dfff"
	if _, err := service.Execute(ctx, retry); err == nil {
		t.Fatal("expected injected write failure")
	}
	if exists := client.Exists(ctx, deduplicator.prefix+strings.ToLower(retry)).Val(); exists != 0 {
		t.Fatal("failed write retained deduplication claim", exists)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE site_daily_statistics DROP CONSTRAINT test_visit_limit"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		totals, err = service.Execute(ctx, retry)
		if err != nil || totals.TotalVisits != 22 || totals.TotalRegisteredUsers != 1 {
			t.Fatal("retry lost or duplicated visit", totals, err)
		}
	}
	if err := client.PExpire(ctx, deduplicator.prefix+strings.ToLower(retry), -time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	if totals, err := service.Execute(ctx, retry); err != nil || totals.TotalVisits != 23 {
		t.Fatal("expired UUID should be accepted again", totals, err)
	}
	// An unavailable deduplication store must not fall back to unguarded SQL writes.
	closed := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR")})
	_ = closed.Close()
	outageRepo := postgres.NewRepository(testutil.GORM(t, pool))
	outageGet := getstatistics.New(outageRepo, NewRedisCache(closed))
	if _, err := recordvisit.New(outageRepo, NewRedisDeduplicator(closed), outageGet).Execute(ctx, "bd341644-4749-4669-ae7a-88ce9803ed11"); err == nil {
		t.Fatal("Redis outage accepted a visit")
	}
	if totals, err := repo.Get(ctx); err != nil || totals.TotalVisits != 23 {
		t.Fatal("Redis outage changed persisted totals", totals, err)
	}
	var day string
	if err := pool.QueryRow(ctx, "SELECT statistic_date::text FROM site_daily_statistics WHERE new_visits > 0").Scan(&day); err != nil {
		t.Fatal(err)
	}
	var expectedDay string
	if err := pool.QueryRow(ctx, "SELECT (now() AT TIME ZONE 'Asia/Shanghai')::date::text").Scan(&expectedDay); err != nil || day != expectedDay {
		t.Fatal("incorrect day boundary", day, expectedDay, err)
	}
}

func TestStatisticsDailyMigration(t *testing.T) {
	ctx, pool, provider := statisticsDatabase(t)
	if _, err := provider.UpTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO users (github_id, github_login, registration_number, created_at) VALUES
    (1, 'before-midnight', 1, '2025-01-01T15:59:59Z'),
    (2, 'after-midnight', 2, '2025-01-01T16:00:00Z');
INSERT INTO site_visits (id, visited_at) VALUES
    ('00000000-0000-4000-8000-000000000001', '2025-01-01T15:59:59Z'),
    ('00000000-0000-4000-8000-000000000002', '2025-01-01T16:00:00Z');
UPDATE site_counters SET value = CASE name WHEN 'visits' THEN 3 ELSE 4 END;`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewRepository(testutil.GORM(t, pool)) // Reading persisted totals does not require Redis.
	checkTotals := func() {
		t.Helper()
		if totals, err := repo.Get(ctx); err != nil || totals != (getstatistics.Totals{TotalVisits: 3, TotalRegisteredUsers: 4}) {
			t.Fatal("migration must preserve cumulative totals", totals, err)
		}
	}
	checkTotals()
	for _, day := range []string{"2025-01-01", "2025-01-02"} {
		var visits, registrations int64
		if err := pool.QueryRow(ctx, "SELECT new_visits, new_registrations FROM site_daily_statistics WHERE statistic_date=$1::date", day).Scan(&visits, &registrations); err != nil || visits != 1 || registrations != 1 {
			t.Fatal("legacy event date must use Shanghai time", day, visits, registrations, err)
		}
	}
	var visits, registrations int64
	if err := pool.QueryRow(ctx, "SELECT new_visits, new_registrations FROM site_daily_statistics WHERE statistic_date=(now() AT TIME ZONE 'Asia/Shanghai')::date").Scan(&visits, &registrations); err != nil || visits != 1 || registrations != 2 {
		t.Fatal("undated historical totals were lost", visits, registrations, err)
	}
	var dropped bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('site_visits') IS NULL AND to_regclass('site_counters') IS NULL").Scan(&dropped); err != nil || !dropped {
		t.Fatal("visit details and old counters must be removed", dropped, err)
	}
	if user, err := authdb.NewRepository(testutil.GORM(t, pool)).Upsert(ctx, authapp.Profile{ID: 3, Login: "next"}); err != nil || user.RegistrationNumber != 5 {
		t.Fatal("migration reused deleted registration ordinals", user, err)
	}
	// Down preserves totals but cannot recreate deleted visit-level records.
	if _, err := provider.DownTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	var total int64
	if err := pool.QueryRow(ctx, "SELECT value FROM site_counters WHERE name='registrations'").Scan(&total); err != nil || total != 5 {
		t.Fatal("rollback lost registrations", total, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if totals, err := repo.Get(ctx); err != nil || totals != (getstatistics.Totals{TotalVisits: 3, TotalRegisteredUsers: 5}) {
		t.Fatal("rollback and upgrade lost totals", totals, err)
	}
}
