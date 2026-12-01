package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	postgres "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/catalog/application/syncproject"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"gitdaily/api/internal/shared/github"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	return pool, provider
}

type syncStateSnapshot struct {
	ProjectID       string
	NextCheckAt     pgtype.Timestamptz
	LastCheckedAt   pgtype.Timestamptz
	LastAttemptedAt pgtype.Timestamptz
	FailureCount    int32
}

func projectSyncState(t *testing.T, pool *pgxpool.Pool, id string) syncStateSnapshot {
	t.Helper()
	var state syncStateSnapshot
	err := pool.QueryRow(context.Background(), "SELECT project_id,next_run_at,last_succeeded_at,last_attempted_at,failure_count FROM project_tasks WHERE task_type='metadata' AND project_id=$1", id).Scan(&state.ProjectID, &state.NextCheckAt, &state.LastCheckedAt, &state.LastAttemptedAt, &state.FailureCount)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func syncFixtureRepository(id int64, path string) githubapi.Repository {
	stars, forks, subscribers := int64(500), int64(10), int64(7)
	return githubapi.Repository{ID: id, Name: "repo", FullName: path, Stars: &stars, Forks: &forks, SubscribersCount: &subscribers,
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
	if err := pool.QueryRow(ctx, `SELECT count(*),count(DISTINCT date_trunc('hour',next_run_at)),bool_and(last_succeeded_at IS NOT NULL AND next_run_at>=now()-interval '1 minute' AND next_run_at<now()+interval '24 hours') FROM project_tasks WHERE task_type='metadata' AND project_id LIKE 'old/%'`).Scan(&count, &hours, &valid); err != nil || count != 3000 || hours < 24 || !valid {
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
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": repo.ID, "name": repo.Name, "full_name": repo.FullName, "visibility": repo.Visibility,
			"stargazers_count": repo.Stars, "forks_count": repo.Forks, "subscribers_count": repo.SubscribersCount,
			"html_url": repo.HTMLURL, "clone_url": repo.CloneURL, "ssh_url": repo.SSHURL,
			"topics": repo.Topics, "default_branch": repo.DefaultBranch,
			"created_at": repo.CreatedAt, "updated_at": repo.UpdatedAt,
		})
	}))
	defer upstream.Close()
	store := postgres.NewRepository(testutil.GORM(t, pool), projecttasksdb.NewStore)
	cache := &fakeCache{}
	service := syncproject.New(store, githubapi.NewClient(upstream.URL, ""), cache)
	service.Configure(24 * time.Hour)

	now := time.Now().UTC().Add(time.Second)
	clock := func() time.Time { return now }
	sharedPause := &github.Pause{}
	service.UsePause(sharedPause)
	service.UseClock(clock)
	exec("UPDATE project_tasks SET next_run_at=$2 WHERE task_type='metadata' AND project_id=$1", "stable/original", now.Add(-time.Hour))
	if err := service.Execute(ctx, "stable/original", store.ClaimSyncProject); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || lastPath.Load() != "/repositories/42" || cache.invalidations != 1 {
		t.Fatal("identity/cache", calls.Load(), lastPath.Load(), cache.invalidations)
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
	exec("UPDATE project_tasks SET next_run_at=$1 WHERE task_type='metadata' AND project_id='later/project'", now.Add(48*time.Hour))
	due := func() {
		exec("UPDATE project_tasks SET next_run_at=$1 WHERE task_type='metadata' AND project_id='stable/original'", now.Add(-time.Second))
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
	if err := service.Execute(ctx, "stable/original", store.ClaimSyncProject); err != nil || calls.Load() != 1 {
		t.Fatal("future task must not fetch", err, calls.Load())
	}
	now = now.Add(time.Hour)
	due()
	if err := service.Execute(ctx, "stable/original", store.ClaimSyncProject); err != nil || xmin() != previous || cache.invalidations != 1 {
		t.Fatal("unchanged data must only update schedule", err, cache.invalidations)
	}
	if !projectSyncState(t, pool, "stable/original").LastCheckedAt.Time.Equal(now) {
		t.Fatal("unchanged check timestamp not advanced")
	}
	stars.Store(501)
	due()
	if err := service.Execute(ctx, "stable/original", store.ClaimSyncProject); err != nil || xmin() == previous || cache.invalidations != 2 {
		t.Fatal("changed stars not published", err)
	}
	status.Store(500)
	for attempt := int32(1); attempt <= 3; attempt++ {
		due()
		if err := service.Execute(ctx, "stable/original", store.ClaimSyncProject); err != nil {
			t.Fatal("recorded upstream failure must not escape", err)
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
	// Services in the same process share memory, without counting limits as failures.
	status.Store(429)
	due()
	before := calls.Load()
	if err := service.Execute(ctx, "stable/original", store.ClaimSyncProject); err == nil {
		t.Fatal("expected rate limit")
	}
	paused := sharedPause.Until()
	if !paused.After(now) {
		t.Fatal(paused)
	}
	other := syncproject.New(store, githubapi.NewClient(upstream.URL, ""), cache)
	other.UsePause(sharedPause)
	other.Configure(24 * time.Hour)
	other.UseClock(clock)
	var limited *githubapi.RateLimitError
	if err := other.Execute(ctx, "stable/original", store.ClaimSyncProject); !errors.As(err, &limited) || calls.Load() != before+1 {
		t.Fatal("shared memory pause ignored", err, calls.Load())
	}
	if projectSyncState(t, pool, "stable/original").FailureCount != 3 {
		t.Fatal("rate limit should not count as a project failure")
	}
	status.Store(200)
	now = paused.Add(time.Second)
	if err := other.Execute(ctx, "stable/original", store.ClaimSyncProject); err != nil {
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
	if err := other.Execute(ctx, "stable/original", store.ClaimSyncProject); err != nil || calls.Load() != before {
		t.Fatal("metadata lock ignored", err)
	}
}
