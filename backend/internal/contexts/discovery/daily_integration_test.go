package discovery

import (
	"context"
	"errors"
	"fmt"
	catalogdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	postgres "gitdaily/api/internal/contexts/discovery/adapters/outbound/postgres/daily"
	moduleredis "gitdaily/api/internal/contexts/discovery/adapters/outbound/redis/daily"
	"gitdaily/api/internal/contexts/discovery/application/generatedaily"
	"gitdaily/api/internal/contexts/discovery/application/listdaily"
	domain "gitdaily/api/internal/contexts/discovery/domain"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"gitdaily/api/internal/testutil"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
)

func TestDailyPostgresPublicationAndConcurrency(t *testing.T) {
	ctx, db := testutil.Database(t)
	if err := db.Exec(`INSERT INTO projects(id,github_id,stars,visibility,synced_at,github_description)
SELECT 'tier'||tier||'/repo'||n, tier*1000+n, stars, 'public', now(), 'usable introduction'
FROM (VALUES (0,1000),(1,10000),(2,20000),(3,30000),(4,50000)) AS tiers(tier,stars)
CROSS JOIN generate_series(1,100) AS n`).Error; err != nil {
		t.Fatal(err)
	}
	store := postgres.NewRepository(db, catalogdb.NewRepository(db, projecttasksdb.NewStore))
	service := dailyTestService(store, nil)
	var workers sync.WaitGroup
	var created atomic.Int32
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			result, err := service.GenerateToday(ctx)
			if err != nil || result.Count != 10 {
				t.Error("concurrent publication must reuse one complete selection", result, err)
			}
			if result.Created {
				created.Add(1)
			}
		}()
	}
	workers.Wait()
	if created.Load() != 1 {
		t.Fatal("exactly one worker must publish", created.Load())
	}
	first, err := service.Query().List(ctx, "")
	if err != nil || len(first.Projects) != 10 {
		t.Fatal(first, err)
	}
	counts := [5]int{}
	seen := map[string]bool{}
	for _, p := range first.Projects {
		counts[domain.StarTier(*p.Stars)]++
		seen[p.ID] = true
	}
	if counts != [5]int{1, 2, 3, 2, 2} {
		t.Fatal("wrong initial quotas", counts)
	}
	service = generatedaily.New(store, nil, "2026-11-06", 20).WithClock(func() time.Time { return time.Date(2026, 11, 6, 0, 5, 0, 0, listdaily.PublicationLocation) })
	result, err := service.GenerateToday(ctx)
	if err != nil || result.Created || result.Count != 10 {
		t.Fatal("configuration changes must not replace a published day", result, err)
	}
	// Future runs read cooldown from SQL, including projects crossing Star tiers.
	changed := first.Projects[0].ID
	if err := db.Exec("UPDATE projects SET stars=200000, github_full_name='renamed/path', archived=true WHERE id=?", changed).Error; err != nil {
		t.Fatal(err)
	}
	updated, err := store.ReadDaily(ctx, "2026-11-06")
	if err != nil || updated.Projects[0].ID != changed || !updated.Projects[0].Archived || *updated.Projects[0].FullName != "renamed/path" || *updated.Projects[0].Stars != 200000 {
		t.Fatal("history must retain order and membership while hydrating renamed/archived metadata", updated, err)
	}
	if err := db.Exec("DELETE FROM projects WHERE id=?", changed).Error; err == nil {
		t.Fatal("published history must restrict project deletion")
	}
	service.WithClock(func() time.Time { return time.Date(2026, 11, 7, 0, 5, 0, 0, listdaily.PublicationLocation) })
	if result, err := service.GenerateToday(ctx); err != nil || result.Count != 20 {
		t.Fatal("next day must use new count", result, err)
	}
	next, err := service.Query().List(ctx, "")
	if err != nil || len(next.Projects) != 20 {
		t.Fatal(next, err)
	}
	for _, p := range next.Projects {
		if seen[p.ID] {
			t.Fatal("cooldown must exclude every project from the previous day", p.ID)
		}
	}
	previous, _ := store.ReadDaily(ctx, "2026-11-06")
	if !reflect.DeepEqual(previous, updated) {
		t.Fatal("tomorrow's publication must not modify today's selection")
	}
}

func TestDailyPostgresEligibilityCooldownAndAtomicity(t *testing.T) {
	ctx, db := testutil.Database(t)
	for _, id := range []string{"pool/eligible", "pool/old31", "pool/old30", "pool/yesterday", "pool/archived", "pool/disabled", "pool/private", "pool/unsynced", "pool/no-description", "pool/low", "pool/stale", "pool/curated"} {
		if err := db.Exec("INSERT INTO projects(id,stars,visibility,synced_at,github_description) VALUES (?,20000,'public',now(),'description')", id).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, sql := range []string{
		"UPDATE projects SET archived=true WHERE id='pool/archived'",
		"UPDATE projects SET disabled=true WHERE id='pool/disabled'",
		"UPDATE projects SET visibility='private' WHERE id='pool/private'",
		"UPDATE projects SET synced_at=NULL WHERE id='pool/unsynced'",
		"UPDATE projects SET github_description='  ' WHERE id IN ('pool/no-description','pool/curated')",
		"UPDATE projects SET description='curated introduction' WHERE id='pool/curated'",
		"UPDATE projects SET stars=999 WHERE id='pool/low'",
		"UPDATE projects SET sync_failed=true WHERE id='pool/stale'",
		"INSERT INTO daily_recommendations VALUES ('2026-10-06',1,'pool/old31'),('2026-10-07',1,'pool/old30'),('2026-11-05',1,'pool/yesterday')",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	store := postgres.NewRepository(db, catalogdb.NewRepository(db, projecttasksdb.NewStore))
	for _, invalid := range [][]string{{"pool/eligible", "pool/eligible"}, {"pool/old30"}, {"pool/not-found"}} {
		if _, err := store.PublishDaily(ctx, "2026-11-06", func([]domain.DailyCandidate) []string { return invalid }); err == nil {
			t.Fatal("invalid selection must roll back", invalid)
		}
		if read, _ := store.ReadDaily(ctx, "2026-11-06"); len(read.Projects) != 0 {
			t.Fatal("failed selection must not leave partial entries")
		}
	}
	result, err := store.PublishDaily(ctx, "2026-11-06", func(candidates []domain.DailyCandidate) []string {
		got := []string{}
		for _, p := range candidates {
			got = append(got, p.ProjectID)
		}
		want := []string{"pool/curated", "pool/eligible", "pool/old31", "pool/stale"}
		if !reflect.DeepEqual(got, want) {
			t.Error("eligibility and preceding 30 calendar days must be enforced", got, want)
		}
		return got
	})
	if err != nil || !result.Created || result.Count != 4 {
		t.Fatal("valid selection", result, err)
	}
	if read, err := store.ReadDaily(ctx, "2026-11-06"); err != nil || !read.Unavailable || len(read.Projects) != 4 {
		t.Fatal("temporary sync failure must retain usable last data", read, err)
	}
	for _, sql := range []string{
		"INSERT INTO daily_recommendations VALUES ('2026-11-07',0,'pool/eligible')",
		"INSERT INTO daily_recommendations VALUES ('2026-11-06',1,'pool/low')",
		"INSERT INTO daily_recommendations VALUES ('2026-11-06',5,'pool/eligible')",
		"INSERT INTO daily_recommendations VALUES ('2026-11-07',1,'pool/missing')",
	} {
		if err := db.Exec(sql).Error; err == nil {
			t.Error("database constraint must reject", sql)
		}
	}
	pool, _ := db.DB()
	provider, err := goose.NewProvider(goose.DialectPostgres, pool, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 24); err != nil {
		t.Fatal("daily migration rollback", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("daily migration reapply", err)
	}
	var projects int64
	if err := db.Table("projects").Count(&projects).Error; err != nil || projects != 12 {
		t.Fatal("migration must preserve project data", projects, err)
	}
}

func dailyTestRedis(t *testing.T) (context.Context, *redis.Client, *moduleredis.RedisDailyCache, string) {
	t.Helper()
	address := os.Getenv("TEST_REDIS_ADDR")
	if address == "" {
		t.Skip("set TEST_REDIS_ADDR; uses isolated keys")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: address, Password: os.Getenv("TEST_REDIS_PASSWORD")})
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("gitdaily:test:daily:%d:", time.Now().UnixNano())
	cache := moduleredis.NewDailyCache(client, time.Minute, 30*time.Second).WithPrefix(prefix)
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
		_ = client.Close()
	})
	return ctx, client, cache, prefix
}

func TestDailyRedisNegativeCachingAndPublicationRace(t *testing.T) {
	ctx, client, cache, prefix := dailyTestRedis(t)
	date := "2026-11-06"
	_, oldVersion, err := cache.Get(ctx, date)
	if !errors.Is(err, redis.Nil) || oldVersion != "0" {
		t.Fatal("missing cache must return a usable revision", oldVersion, err)
	}
	empty := listdaily.DailyResult{Date: date, Projects: []listdaily.Project{}}
	if err := cache.Set(ctx, empty, oldVersion); err != nil {
		t.Fatal(err)
	}
	if ttl := client.TTL(ctx, prefix+date+":"+oldVersion).Val(); ttl <= 0 || ttl > 30*time.Second {
		t.Fatal("empty publication must use short negative TTL", ttl)
	}
	if got, _, err := cache.Get(ctx, date); err != nil || len(got.Projects) != 0 {
		t.Fatal("empty publication must be a cache hit", got, err)
	}
	if err := cache.Invalidate(ctx, date); err != nil {
		t.Fatal(err)
	}
	// Simulate a read started before publication finishing after invalidation.
	if err := cache.Set(ctx, empty, oldVersion); err != nil {
		t.Fatal(err)
	}
	_, newVersion, err := cache.Get(ctx, date)
	if !errors.Is(err, redis.Nil) || newVersion == oldVersion {
		t.Fatal("late empty writes must not restore the active negative cache", newVersion, err)
	}
	full := listdaily.DailyResult{Date: date, Projects: []listdaily.Project{{ID: "stable/repo", Archived: true}}}
	if err := cache.Set(ctx, full, newVersion); err != nil {
		t.Fatal(err)
	}
	if got, _, err := cache.Get(ctx, date); err != nil || len(got.Projects) != 1 || !got.Projects[0].Archived {
		t.Fatal("cache must retain published membership", got, err)
	}
	if ttl := client.TTL(ctx, prefix+date+":"+newVersion).Val(); ttl <= 30*time.Second || ttl > time.Minute {
		t.Fatal("published data must use positive TTL", ttl)
	}
	if err := client.Set(ctx, prefix+date+":"+newVersion, "null", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cache.Get(ctx, date); err == nil {
		t.Fatal("corrupt cache must fall back to storage")
	}
}

func TestDailyRedisDoesNotCacheDatabaseFailure(t *testing.T) {
	ctx, _, cache, _ := dailyTestRedis(t)
	var reads atomic.Int32
	store := &dailyTestStore{read: func(_ context.Context, date string) (listdaily.DailyResult, error) {
		if reads.Add(1) == 1 {
			return listdaily.DailyResult{}, errors.New("database unavailable")
		}
		return listdaily.DailyResult{Date: date, Projects: []listdaily.Project{}}, nil
	}}
	service := dailyTestService(store, cache)
	if _, err := service.Query().List(ctx, ""); err == nil {
		t.Fatal("database failure must propagate")
	}
	if _, err := service.Query().List(ctx, ""); err != nil || reads.Load() != 2 {
		t.Fatal("failure must not have created a negative cache", reads.Load(), err)
	}
	if _, err := service.Query().List(ctx, ""); err != nil || reads.Load() != 2 {
		t.Fatal("confirmed empty result should prevent cache penetration", reads.Load(), err)
	}
}
