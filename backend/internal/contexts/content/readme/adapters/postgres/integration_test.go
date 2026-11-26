package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	projectsdb "gitdaily/api/internal/contexts/catalog/projects/adapters/postgres"
	"gitdaily/api/internal/contexts/content/readme/adapters/renderer"

	modulehttp "gitdaily/api/internal/contexts/content/readme/adapters/http"

	application "gitdaily/api/internal/contexts/content/readme/application"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestProjectDetailPostgresIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; test uses an isolated schema")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("gitdaily_readme_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 17); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id,github_full_name,github_name) VALUES('public','old/repo','new/renamed','renamed');
 INSERT INTO project_enrichments(project_id,description) VALUES('old/repo','curated description');`); err != nil {
		t.Fatal(err)
	}
	// Seed retired state before upgrading, alongside an independent introduction.
	if _, err := pool.Exec(ctx, `INSERT INTO project_readme_summaries(project_id,readme_hash,summary,status)
 VALUES('old/repo',$1,'historical summary','ready');`, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO project_readme_summary_jobs(project_id,readme_hash,status,attempts,last_error)
 VALUES('old/repo',$1,'failed',1,'historical failure');`, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(testutil.GORM(t, pool))
	handler := modulehttp.NewHandler(application.NewService(store, nil, projectsdb.NewRepository(testutil.GORM(t, pool)), renderer.RenderHTML))
	router := gin.New()
	router.GET("/projects/:owner/:repo", handler.Detail)
	request := func(path string, status int) modulehttp.DetailResponse {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != status {
			t.Fatalf("%s: want %d got %d: %s", path, status, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("detail/errors must not be cached")
		}
		var response modulehttp.DetailResponse
		if status == 200 {
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
				t.Fatal(err)
			}
			if _, exists := fields["summary"]; exists {
				t.Fatal("detail must not expose the retired README summary")
			}
		}
		return response
	}
	request("/projects/missing/repo", 404)
	request("/projects/owner/bad!", 400)
	before := request("/projects/NEW/RENAMED", 200)
	if before.Project.ID != "old/repo" || before.Readme != nil {
		t.Fatalf("invalid missing README or stable ID: %#v", before)
	}
	content := "# Real README\n\n![demo](./demo.gif)"
	bytes := sha256.Sum256([]byte(content))
	hash := hex.EncodeToString(bytes[:])
	source := "https://github.com/new/renamed/blob/" + strings.Repeat("a", 40) + "/README.md"
	if err := store.Save(ctx, "old/repo", source, strings.Repeat("a", 40), hash, content, renderer.ExtractMedia(content, "new/renamed", strings.Repeat("a", 40), "README.md")); err != nil {
		t.Fatal(err)
	}
	saved := request("/projects/old/repo", 200)
	if saved.Readme == nil || saved.Readme.Content == nil || *saved.Readme.Content != content || saved.Project.Description != "curated description" {
		t.Fatal("README sync must preserve the project introduction", saved)
	}
	if saved.Readme.HTML == nil || !strings.Contains(*saved.Readme.HTML, "/"+strings.Repeat("a", 40)+"/demo.gif") {
		t.Fatal("detail must return stored HTML with commit-pinned media", saved.Readme)
	}
	// HTML-only reads omit raw Markdown in both SQL and the HTTP response.
	htmlOnly := request("/projects/new/renamed?readme=html", 200)
	if htmlOnly.Readme == nil || htmlOnly.Readme.Content != nil || htmlOnly.Readme.HTML == nil || *htmlOnly.Readme.HTML != *saved.Readme.HTML {
		t.Fatal("HTML-only response lost HTML or included Markdown", htmlOnly)
	}
	withoutRaw, _, err := store.ReadDetail(ctx, "old/repo", application.DetailOptions{HTMLOnly: true})
	if err != nil || withoutRaw == nil || withoutRaw.Content != "" {
		t.Fatal("HTML-only SQL still transferred Markdown", withoutRaw, err)
	}
	request("/projects/new/renamed?readme=invalid", 400)
	for range 2 {
		if _, err := provider.Up(ctx); err != nil {
			t.Fatal("retire summaries and repeat upgrade", err)
		}
	}
	assertReadmeSummaryTablesRemoved(t, ctx, pool)
	got := request("/projects/new/renamed", 200)
	if got.Project.Description != saved.Project.Description || got.Readme == nil || got.Readme.Content == nil || *got.Readme.Content != *saved.Readme.Content || got.Readme.HTML == nil || *got.Readme.HTML != *saved.Readme.HTML {
		t.Fatal("retiring summaries must preserve introductions, Markdown and HTML", got)
	}
	var media int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM project_readme_media WHERE project_id='old/repo'").Scan(&media); err != nil || media != 1 {
		t.Fatal("retiring summaries must preserve media", media, err)
	}
	if err := store.Save(ctx, "old/repo", source, strings.Repeat("a", 40), hash, content, nil); err != nil {
		t.Fatal("README must save without retired tables", err)
	}
	if _, err := provider.DownTo(ctx, 17); err != nil {
		t.Fatal("restore retired schema", err)
	}
	var retiredRows int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM project_readme_summary_jobs) + (SELECT count(*) FROM project_readme_summaries)").Scan(&retiredRows); err != nil || retiredRows != 0 {
		t.Fatal("rollback recreates empty tables; old data requires a backup", retiredRows, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("reapply retirement", err)
	}
	assertReadmeSummaryTablesRemoved(t, ctx, pool)
	if got := request("/projects/new/renamed", 200); got.Project.Description != "curated description" {
		t.Fatal("upgrade and rollback must preserve the introduction", got)
	}
	if _, err := pool.Exec(ctx, "UPDATE project_readmes SET content_hash=$1 WHERE project_id='old/repo'", strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if got := request("/projects/old/repo", 200); got.Readme.HTML != nil {
		t.Fatal("must not expose HTML for a different README version")
	}
	pool.Close()
	request("/projects/old/repo", 503)
}

func assertReadmeSummaryTablesRemoved(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var removed bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass(current_schema() || '.project_readme_summaries') IS NULL
 AND to_regclass(current_schema() || '.project_readme_summary_jobs') IS NULL
 AND to_regclass(current_schema() || '.project_readme_summary_jobs_due_idx') IS NULL`).Scan(&removed); err != nil || !removed {
		t.Fatal("retired summary tables and task index must be absent", removed, err)
	}
}
