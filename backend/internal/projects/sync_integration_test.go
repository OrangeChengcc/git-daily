package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func projectSyncDatabase(t *testing.T) (*pgxpool.Pool, *goose.Provider) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL; tests use an isolated temporary schema")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("gitdaily_project_sync_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer admin.Close()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	t.Cleanup(func() { _ = sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("../../../database/schema"))
	if err != nil {
		t.Fatal(err)
	}
	return pool, provider
}

func projectSyncState(t *testing.T, pool *pgxpool.Pool, id string) projectSyncStateRow {
	t.Helper()
	var state projectSyncStateRow
	err := pool.QueryRow(context.Background(), "SELECT project_id,next_check_at,last_checked_at,last_attempted_at,failure_count FROM project_sync_state WHERE project_id=$1", id).Scan(&state.ProjectID, &state.NextCheckAt, &state.LastCheckedAt, &state.LastAttemptedAt, &state.FailureCount)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func syncFixtureRepository(id int64, path string) github.Repository {
	stars, forks, subscribers := int64(500), int64(10), int64(7)
	return github.Repository{ID: id, Name: "repo", FullName: path, Stars: &stars, Forks: &forks, SubscribersCount: &subscribers,
		HTMLURL: "https://github.com/" + path, CloneURL: "https://github.com/" + path + ".git", SSHURL: "git@github.com:" + path + ".git", Visibility: "public", Topics: []string{}, DefaultBranch: "main",
		CreatedAt: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func TestProjectDailyScheduleMigrationIntegration(t *testing.T) {
	ctx := context.Background()
	pool, provider := projectSyncDatabase(t)
	if _, err := provider.UpTo(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(id,synced_at,stars) SELECT 'old/project-'||i,now()-interval '2 hours',i FROM generate_series(1,3000)i;
 INSERT INTO projects(id)VALUES('new/project');`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var count, hours int
	var valid bool
	if err := pool.QueryRow(ctx, `SELECT count(*),count(DISTINCT date_trunc('hour',next_check_at)),bool_and(last_checked_at IS NOT NULL AND next_check_at>=now()-interval '1 minute' AND next_check_at<now()+interval '24 hours') FROM project_sync_state WHERE project_id LIKE 'old/%'`).Scan(&count, &hours, &valid); err != nil || count != 3000 || hours < 24 || !valid {
		t.Fatal(count, hours, valid, err)
	}
	state := projectSyncState(t, pool, "new/project")
	if state.LastCheckedAt.Valid || state.NextCheckAt.Time.After(time.Now()) {
		t.Fatal(state)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(id)VALUES('favorite/new'),('trending/new')`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"favorite/new", "trending/new"} {
		if state := projectSyncState(t, pool, id); state.LastCheckedAt.Valid || state.NextCheckAt.Time.After(time.Now()) {
			t.Fatal(state)
		}
	}
	if _, err := provider.DownTo(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM projects").Scan(&count); err != nil || count != 3003 {
		t.Fatal("rollback lost projects", count, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestProjectDailyHTTPIntegration(t *testing.T) {
	ctx := context.Background()
	pool, provider := projectSyncDatabase(t)
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO projects(id,github_id)VALUES('stable/original',42),('later/project',43)`)
	var calls atomic.Int32
	var status atomic.Int32
	status.Store(200)
	var stars atomic.Int64
	stars.Store(500)
	var lastPath atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		lastPath.Store(r.URL.Path)
		if status.Load() != 200 {
			if status.Load() == 429 {
				w.Header().Set("Retry-After", "7200")
			}
			w.WriteHeader(int(status.Load()))
			return
		}
		id, path := int64(42), "moved/repo"
		if strings.HasSuffix(r.URL.Path, "/43") {
			id, path = 43, "later/project"
		}
		repo := syncFixtureRepository(id, path)
		value := stars.Load()
		repo.Stars = &value
		_ = json.NewEncoder(w).Encode(repo)
	}))
	defer upstream.Close()
	store := NewRepository(testutil.GORM(t, pool))
	cache := &fakeCache{}
	service := NewService(store, github.NewClient(upstream.URL, ""), cache)
	service.Configure(1, 24*time.Hour)
	service.requestInterval = 0
	now := time.Now().UTC().Add(time.Second)
	service.now = func() time.Time { return now }
	// Explicit ordering makes the renamed repository the first due candidate.
	exec("UPDATE project_sync_state SET next_check_at=$2 WHERE project_id=$1", "stable/original", now.Add(-time.Hour))
	if err := service.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || lastPath.Load() != "/repositories/42" || cache.invalidations != 1 {
		t.Fatal("batch/identity/cache", calls.Load(), lastPath.Load(), cache.invalidations)
	}
	state := projectSyncState(t, pool, "stable/original")
	if !state.LastCheckedAt.Time.Equal(now) || !state.NextCheckAt.Time.Equal(now.Add(24*time.Hour)) {
		t.Fatal(state)
	}
	project, err := store.GetProject(ctx, "moved/repo")
	if err != nil || project.ID != "stable/original" || *project.Stars != 500 {
		t.Fatal(project, err)
	}
	// Defer the other task so the following requests target only the first.
	exec("UPDATE project_sync_state SET next_check_at=$1 WHERE project_id='later/project'", now.Add(48*time.Hour))
	due := func() {
		exec("UPDATE project_sync_state SET next_check_at=$1 WHERE project_id='stable/original'", now.Add(-time.Second))
	}
	xmin := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, "SELECT xmin::text FROM projects WHERE id='stable/original'").Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	previous := xmin()
	if err := service.Sync(ctx); err != nil || calls.Load() != 1 {
		t.Fatal("future task must not fetch", err, calls.Load())
	}
	now = now.Add(time.Hour)
	due()
	if err := service.Sync(ctx); err != nil || xmin() != previous || cache.invalidations != 1 {
		t.Fatal("unchanged data must only update schedule", err, cache.invalidations)
	}
	if !projectSyncState(t, pool, "stable/original").LastCheckedAt.Time.Equal(now) {
		t.Fatal("unchanged check timestamp not advanced")
	}
	stars.Store(501)
	due()
	if err := service.Sync(ctx); err != nil || xmin() == previous || cache.invalidations != 2 {
		t.Fatal("changed stars not published", err)
	}
	status.Store(500)
	for attempt := int32(1); attempt <= 3; attempt++ {
		due()
		if err := service.Sync(ctx); err == nil {
			t.Fatal("expected upstream failure")
		}
		state = projectSyncState(t, pool, "stable/original")
		delay := time.Hour
		if attempt >= 3 {
			delay = 6 * time.Hour
		}
		if state.FailureCount != attempt || !state.NextCheckAt.Time.Equal(now.Add(delay)) {
			t.Fatal("failure retry", state)
		}
	}
	if cache.invalidations != 3 {
		t.Fatal("repeated failures must not repeatedly invalidate", cache.invalidations)
	}
	project, err = store.GetProject(ctx, "stable/original")
	if err != nil || *project.Stars != 501 {
		t.Fatal("failure overwrote good metadata", project, err)
	}
	// A shared pause survives recreation, without counting rate limits as failures.
	status.Store(429)
	due()
	before := calls.Load()
	if err := service.Sync(ctx); err == nil {
		t.Fatal("expected rate limit")
	}
	paused, err := store.SyncPausedUntil(ctx)
	if err != nil || !paused.After(now) {
		t.Fatal(paused, err)
	}
	other := NewService(store, github.NewClient(upstream.URL, ""), cache)
	other.Configure(1, 24*time.Hour)
	other.requestInterval = 0
	other.now = service.now
	if err := other.Sync(ctx); err != nil || calls.Load() != before+1 {
		t.Fatal("persisted pause ignored", err, calls.Load())
	}
	readmePause, pauseErr := newQueries(testutil.GORM(t, pool)).GetProjectSyncPause(ctx)
	if pauseErr != nil || !readmePause.Time.Equal(paused) {
		t.Fatal("README and metadata must share API pause", readmePause, pauseErr)
	}
	if projectSyncState(t, pool, "stable/original").FailureCount != 3 {
		t.Fatal("rate limit should not count as a project failure")
	}
	status.Store(200)
	now = paused.Add(time.Second)
	if err := other.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if projectSyncState(t, pool, "stable/original").FailureCount != 0 {
		t.Fatal("success did not reset failures")
	}
	// Competing worker skips without any network request.
	release, acquired, err := store.TrySyncLock(ctx)
	if err != nil || !acquired {
		t.Fatal(err)
	}
	defer release()
	due()
	before = calls.Load()
	if err := other.Sync(ctx); err != nil || calls.Load() != before {
		t.Fatal("metadata lock ignored", err)
	}
}

type syncBoardSource struct{}

func (syncBoardSource) GetTrending(context.Context, string) ([]github.TrendingEntry, error) {
	return []github.TrendingEntry{{Repository: "owner/repo", Growth: 10}}, nil
}

func TestTrendingReusesDailyMetadataIntegration(t *testing.T) {
	ctx := context.Background()
	pool, provider := projectSyncDatabase(t)
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	repo := syncFixtureRepository(42, "owner/repo")
	store := NewRepository(testutil.GORM(t, pool))
	if _, err := store.ImportRepository(ctx, repo); err != nil {
		t.Fatal(err)
	}
	state := projectSyncState(t, pool, "owner/repo")
	if !state.LastCheckedAt.Valid || state.NextCheckAt.Time.Sub(state.LastCheckedAt.Time) != 24*time.Hour {
		t.Fatal("import must advance daily schedule", state)
	}
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); _ = json.NewEncoder(w).Encode(repo) }))
	defer upstream.Close()
	cache := &fakeCache{}
	service := NewOfficialTrendingService(store, github.NewClient(upstream.URL, ""), syncBoardSource{}, nil, cache, time.Hour)
	if err := service.Sync(ctx); err != nil || calls.Load() != 0 || cache.invalidations != 0 {
		t.Fatal("fresh Trending project was fetched again", err, calls.Load(), cache.invalidations)
	}
	if _, err := pool.Exec(ctx, "UPDATE project_sync_state SET last_checked_at=now()-interval '25 hours',next_check_at=now()-interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	if err := service.Sync(ctx); err != nil || calls.Load() != 1 || cache.invalidations != 0 {
		t.Fatal("one expired fetch, unchanged metadata should not invalidate", err, calls.Load(), cache.invalidations)
	}
	if err := service.Sync(ctx); err != nil || calls.Load() != 1 {
		t.Fatal("repeat Trending must reuse refreshed metadata", err, calls.Load())
	}
	// Trending must honor failure backoff rather than fetch at every board refresh.
	if _, err := store.RecordSyncFailure(ctx, "owner/repo", time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := service.Sync(ctx); err != nil || calls.Load() != 1 {
		t.Fatal("Trending bypassed failed-project retry schedule", err, calls.Load())
	}
	// A late incomplete Star-list payload cannot overwrite complete metadata.
	preview := repo
	wrongStars := int64(1)
	preview.Stars = &wrongStars
	preview.SubscribersCount = nil
	if err := store.Save(ctx, "owner/repo", preview); err != nil {
		t.Fatal(err)
	}
	project, err := store.GetProject(ctx, "owner/repo")
	if err != nil || *project.Stars != 500 {
		t.Fatal("late preview overwrote metadata", project, err)
	}
}

func TestTop100UsesSharedAPIPause(t *testing.T) {
	store := &fakeTop100Store{latestErr: pgx.ErrNoRows, paused: time.Now().Add(time.Hour)}
	client := &fakeTop100Client{result: top100Fixture()}
	service := NewTop100Service(store, client, nil)
	if err := service.Sync(context.Background(), false); err == nil || client.searchCalls != 0 {
		t.Fatal("Top100 must honor shared pause", err, client.searchCalls)
	}
}
