package postgres

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/github"
	projectsdb "gitdaily/api/internal/contexts/catalog/projects/adapters/postgres"
	"gitdaily/api/internal/contexts/content/readme/adapters/renderer"

	modulehttp "gitdaily/api/internal/contexts/content/readme/adapters/http"

	application "gitdaily/api/internal/contexts/content/readme/application"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func readmeTestDatabase(t *testing.T) (*pgxpool.Pool, *goose.Provider) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; all test writes use an isolated schema")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("gitdaily_readme_sync_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer admin.Close()
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(databaseURL)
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

func TestReadmeScheduleMigrationIntegration(t *testing.T) {
	ctx := context.Background()
	pool, provider := readmeTestDatabase(t)
	if _, err := provider.UpTo(ctx, 19); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id) SELECT 'public', 'old/project-'||i FROM generate_series(1,3000) i;
 INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 SELECT id,'https://github.com/'||id||'/blob/main/README.md',repeat('a',64),'saved',5,now()-interval '1 day' FROM projects;
 INSERT INTO projects(visibility,id) VALUES('public','new/project');`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var count, distinctHours int
	var valid bool
	if err := pool.QueryRow(ctx, `SELECT count(*),count(DISTINCT date_trunc('hour',next_run_at)),
 bool_and(status='ready' AND last_succeeded_at IS NOT NULL AND next_run_at>=now()-interval '1 minute' AND next_run_at<now()+interval '7 days')
 FROM project_tasks WHERE task_type='readme' AND project_id LIKE 'old/%'`).Scan(&count, &distinctHours, &valid); err != nil || count != 3000 || distinctHours < 160 || !valid {
		t.Fatal("existing snapshots must be spread across seven days", count, distinctHours, valid, err)
	}
	state, err := newQueries(testutil.GORM(t, pool)).GetReadmeSyncState(ctx, "new/project")
	if err != nil || state.Status != "pending" || state.LastCheckedAt.Valid || state.NextCheckAt.Time.After(time.Now()) {
		t.Fatal(state, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id) VALUES('public','favorite/new'),('public','trending/new')`); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM project_tasks WHERE task_type='readme' AND project_id IN ('favorite/new','trending/new') AND status='pending' AND next_run_at<=now()`).Scan(&count); err != nil || count != 2 {
		t.Fatal("new imports need immediate tasks", count, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 19); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM project_readmes`).Scan(&count); err != nil || count != 3000 {
		t.Fatal("rollback lost snapshots", count, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestReadmeSyncHTTPIntegration(t *testing.T) {
	ctx := context.Background()
	pool, provider := readmeTestDatabase(t)
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO projects(visibility,id) VALUES('public','a/good'),('public','b/missing'),('public','c/failure')`)
	const content = "# Demo\n\n![Diagram](./diagram.png)\n\n## Sponsors\n![Sponsor](./sponsor.png)\n\n## Usage\nUseful instructions."
	var calls atomic.Int32
	var goodStatus, failureStatus atomic.Int32
	goodStatus.Store(200)
	failureStatus.Store(500)
	var commit atomic.Value
	commit.Store(strings.Repeat("a", 40))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if strings.HasSuffix(r.URL.Path, "/commits") {
			_, _ = fmt.Fprintf(w, `[{"sha":%q}]`, commit.Load().(string))
			return
		}
		status := 200
		if strings.Contains(r.URL.Path, "b/missing") {
			status = 404
		}
		if strings.Contains(r.URL.Path, "c/failure") {
			status = int(failureStatus.Load())
		}
		if strings.Contains(r.URL.Path, "a/good") {
			status = int(goodStatus.Load())
		}
		if status != 200 {
			if status == 429 {
				w.Header().Set("Retry-After", "3600")
			}
			w.WriteHeader(status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"name": "README.md", "path": "docs/README.md", "sha": "blob", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(content))})
	}))
	defer upstream.Close()
	store := NewRepository(testutil.GORM(t, pool))
	service := application.NewService(store, github.NewClient(upstream.URL, ""), nil, renderer.RenderHTML)
	service.Configure(2, 7*24*time.Hour)
	now := time.Now().UTC().Add(time.Second)
	clock := func() time.Time { return now }
	sharedPause := &github.Pause{}
	service.UsePause(sharedPause)
	service.WithClock(clock)
	state := func(id string) projectReadmeSyncStateRow {
		t.Helper()
		row, err := store.queries.GetReadmeSyncState(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	due := func(id string) {
		exec(`UPDATE project_tasks SET next_run_at=$2 WHERE task_type='readme' AND project_id=$1`, id, now.Add(-time.Second))
	}
	if err := service.SyncReadmes(ctx); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 4 {
		t.Fatal("batch must stop at two projects", calls.Load())
	}
	for _, id := range []string{"a/good", "b/missing"} {
		row := state(id)
		if !row.LastCheckedAt.Time.Equal(now) || !row.NextCheckAt.Time.Equal(now.Add(7*24*time.Hour)) || row.FailureCount != 0 {
			t.Fatal(row)
		}
	}
	row, err := store.queries.GetProjectReadmeDetail(ctx, getProjectReadmeDetailParams{ProjectID: "a/good", RendererVersion: renderer.RendererVersion})
	if err != nil || !row.Html.Valid || strings.Contains(row.Html.String, "sponsor.png") || row.Content != content {
		t.Fatal("raw content and filtered HTML", row, err)
	}
	media, err := store.listMediaRows(ctx, "a/good")
	if err != nil || len(media) != 1 || !strings.Contains(media[0].Url, "diagram.png") {
		t.Fatal(media, err)
	}
	if err := service.SyncReadmes(ctx); err == nil {
		t.Fatal("network failure must be reported")
	}
	failed := state("c/failure")
	if failed.FailureCount != 1 || !failed.NextCheckAt.Time.Equal(now.Add(time.Hour)) || failed.LastCheckedAt.Valid {
		t.Fatal("failed checks need one-hour retry", failed)
	}
	beforeCalls := calls.Load()
	if err := service.SyncReadmes(ctx); err != nil || calls.Load() != beforeCalls {
		t.Fatal("future tasks must not be fetched", err)
	}
	// Identical results update only state; content, HTML and media row versions stay intact.
	versions := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, `SELECT r.xmin::text||'/'||h.xmin::text||'/'||m.xmin::text FROM project_readmes r JOIN project_readme_renders h USING(project_id) JOIN project_readme_media m USING(project_id) WHERE r.project_id='a/good'`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	beforeVersions := versions()
	now = now.Add(time.Minute)
	due("a/good")
	if err := service.SyncReadmes(ctx); err != nil {
		t.Fatal(err)
	}
	if versions() != beforeVersions {
		t.Fatal("unchanged README was rewritten")
	}
	commit.Store(strings.Repeat("b", 40))
	due("a/good")
	if err := service.SyncReadmes(ctx); err != nil {
		t.Fatal(err)
	}
	changed, _ := store.queries.GetProjectReadmeDetail(ctx, getProjectReadmeDetailParams{ProjectID: "a/good", RendererVersion: renderer.RendererVersion})
	if !strings.Contains(changed.Html.String, strings.Repeat("b", 40)+"/docs/diagram.png") {
		t.Fatal("commit changes must refresh media links", changed)
	}
	// Absent README hides an old snapshot; a later network error must not resurrect it.
	goodStatus.Store(404)
	due("a/good")
	if err := service.SyncReadmes(ctx); err != nil {
		t.Fatal(err)
	}
	if state("a/good").Status != "missing" {
		t.Fatal("expected missing state")
	}
	if _, err := store.queries.GetProjectReadmeDetail(ctx, getProjectReadmeDetailParams{ProjectID: "a/good", RendererVersion: renderer.RendererVersion}); err != sql.ErrNoRows {
		t.Fatal("old snapshot must be hidden", err)
	}
	if media, err := store.listMediaRows(ctx, "a/good"); err != nil || len(media) != 0 {
		t.Fatal("absent README must hide old media", media, err)
	}
	goodStatus.Store(500)
	due("a/good")
	if err := service.SyncReadmes(ctx); err == nil {
		t.Fatal("network failure expected")
	}
	if state("a/good").Status != "missing" {
		t.Fatal("network failure resurrected missing README")
	}
	// Third consecutive failure backs off to six hours.
	exec(`UPDATE project_tasks SET failure_count=2 WHERE task_type='readme' AND project_id='c/failure'`)
	due("c/failure")
	if err := service.SyncReadmes(ctx); err == nil {
		t.Fatal("failure expected")
	}
	if got := state("c/failure"); got.FailureCount != 3 || !got.NextCheckAt.Time.Equal(now.Add(6*time.Hour)) {
		t.Fatal(got)
	}
	// A second service using the same process pause skips upstream requests.
	failureStatus.Store(429)
	due("c/failure")
	if err := service.SyncReadmes(ctx); err == nil {
		t.Fatal("rate limit expected")
	}
	pause := sharedPause.Until()
	if !pause.After(now) {
		t.Fatal(pause)
	}
	other := application.NewService(store, github.NewClient(upstream.URL, ""), nil, renderer.RenderHTML)
	other.UsePause(sharedPause)
	other.WithClock(clock)
	beforeCalls = calls.Load()
	if err := other.SyncReadmes(ctx); err != nil || calls.Load() != beforeCalls {
		t.Fatal("shared pause was ignored", err)
	}
	now = pause.Add(time.Second)
	failureStatus.Store(200)
	goodStatus.Store(200)
	if err := service.SyncReadmes(ctx); err != nil {
		t.Fatal("resume", err)
	}
	if got := state("c/failure"); got.FailureCount != 0 || got.Status != "ready" {
		t.Fatal("successful retry must clear failure count", got)
	}
	// Public detail endpoint exposes absence separately from pending/error.
	handler := modulehttp.NewHandler(application.NewService(store, nil, projectsdb.NewRepository(testutil.GORM(t, pool)), renderer.RenderHTML))
	router := gin.New()
	router.GET("/projects/:owner/:repo", handler.Detail)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/projects/b/missing", nil))
	var detail modulehttp.DetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil || rec.Code != 200 || detail.ReadmeStatus != "missing" || detail.Readme != nil {
		t.Fatal(rec.Body.String(), err)
	}
}

func TestReadmeSyncLockAndInitializationIntegration(t *testing.T) {
	ctx := context.Background()
	pool, provider := readmeTestDatabase(t)
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id) VALUES('public','owner/one'),('public','owner/two')`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(testutil.GORM(t, pool))
	reader := &readmeReader{readme: github.README{Content: "# Initial", CommitSHA: strings.Repeat("a", 40), Path: "README.md"}}
	service := application.NewService(store, reader, nil, renderer.RenderHTML)
	service.Configure(1, 7*24*time.Hour)
	release, acquired, err := store.TryLock(ctx, 714203506)
	if err != nil || !acquired {
		t.Fatal(err)
	}
	defer release()
	if err := service.SyncReadmes(ctx); err != nil || reader.calls != 0 {
		t.Fatal("competing worker must skip", err)
	}
	release()
	if err := service.InitializeReadmes(ctx); err != nil || reader.calls != 2 {
		t.Fatal("initialization must drain batches", reader.calls, err)
	}
	if err := service.InitializeReadmes(ctx); err != nil || reader.calls != 2 {
		t.Fatal("initialization must be resumable and idempotent", reader.calls, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE project_tasks SET next_run_at=now()-interval '1 hour' WHERE task_type='readme'`); err != nil {
		t.Fatal(err)
	}
	if err := service.InitializeReadmes(ctx); err != nil || reader.calls != 2 {
		t.Fatal("initializer must leave regular rotation alone", err)
	}
	if err := service.SyncReadmes(ctx); err != nil || reader.calls != 3 {
		t.Fatal("regular worker must process bounded due work", reader.calls, err)
	}
}
