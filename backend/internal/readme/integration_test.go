package readme

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gitdaily/api/internal/projects"
	"github.com/go-chi/chi/v5"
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
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("../../../database/schema"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("migration must be repeatable", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO categories(name,position) VALUES('tools',1);
 INSERT INTO projects(id,github_full_name,github_name,category,description) VALUES('old/repo','new/renamed','renamed','tools','curated description');`); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(pool)
	handler := NewHandler(store, projects.NewRepository(pool))
	router := chi.NewRouter()
	router.Get("/projects/{owner}/{repo}", handler.Detail)
	request := func(path string, status int) DetailResponse {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != status {
			t.Fatalf("%s: want %d got %d: %s", path, status, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("detail/errors must not be cached")
		}
		var response DetailResponse
		if status == 200 {
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
		}
		return response
	}
	request("/projects/missing/repo", 404)
	request("/projects/owner/bad!", 400)
	before := request("/projects/NEW/RENAMED", 200)
	if before.Project.ID != "old/repo" || before.Readme != nil || before.Summary != nil {
		t.Fatalf("invalid missing README or stable ID: %#v", before)
	}
	content := "# Real README\n\n![demo](./demo.gif)"
	bytes := sha256.Sum256([]byte(content))
	hash := hex.EncodeToString(bytes[:])
	source := "https://github.com/new/renamed/blob/" + strings.Repeat("a", 40) + "/README.md"
	if err := store.Save(ctx, "old/repo", source, strings.Repeat("a", 40), hash, content, ExtractMedia(content, "new/renamed", strings.Repeat("a", 40), "README.md")); err != nil {
		t.Fatal(err)
	}
	pending := request("/projects/old/repo", 200)
	if pending.Readme == nil || pending.Readme.Content != content || pending.Summary == nil || pending.Summary.Status != "pending" || pending.Summary.Text != "" {
		t.Fatal("missing real README/pending state", pending)
	}
	if err := NewService(store, nil, nil, nil).ProcessSummaries(ctx); err != nil {
		t.Fatal(err)
	}
	jobs, err := store.Claim(ctx, 2)
	if err != nil || len(jobs) != 1 {
		t.Fatal("nil AI must leave job pending", jobs, err)
	}
	if got := request("/projects/new/renamed", 200); got.Summary.Status != "processing" {
		t.Fatal("must expose processing state")
	}
	if err := store.SaveSummary(ctx, jobs[0], "真实 AI 摘要", "test-model"); err != nil {
		t.Fatal(err)
	}
	ready := request("/projects/new/renamed", 200)
	if ready.Summary.Status != "ready" || ready.Summary.Text != "真实 AI 摘要" || ready.Summary.GeneratedAt == nil || ready.Project.Description != "真实 AI 摘要" {
		t.Fatal("summary was not atomically published", ready)
	}
	if _, err := pool.Exec(ctx, "UPDATE project_readmes SET content_hash=$1 WHERE project_id='old/repo'", strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	if got := request("/projects/old/repo", 200); got.Summary != nil {
		t.Fatal("must not expose summary for a different README version")
	}
	if err := store.SaveSummary(ctx, jobs[0], "stale summary", "test-model"); err == nil {
		t.Fatal("stale publication must fail")
	}
	var summary string
	if err := pool.QueryRow(ctx, "SELECT summary FROM project_readme_summaries WHERE project_id='old/repo'").Scan(&summary); err != nil || summary != "真实 AI 摘要" {
		t.Fatal("stale transaction changed summary", summary, err)
	}
	pool.Close()
	request("/projects/old/repo", 503)
}
