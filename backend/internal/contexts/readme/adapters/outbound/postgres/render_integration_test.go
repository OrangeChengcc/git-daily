package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	"gitdaily/api/internal/contexts/readme/adapters/outbound/renderer"
	"gitdaily/api/internal/contexts/readme/application/renderreadmes"
	"gitdaily/api/internal/contexts/readme/application/syncreadmes"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"gitdaily/api/internal/testutil"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type readmeReader struct {
	readme githubapi.README
	calls  int
}

func (r *readmeReader) GetREADME(context.Context, string) (githubapi.README, error) {
	r.calls++
	return r.readme, nil
}

func TestReadmeRenderPostgresIntegration(t *testing.T) {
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
	schema := fmt.Sprintf("gitdaily_render_test_%d", time.Now().UnixNano())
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
	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	content := "# Saved README\n\n![demo](./demo.png)"
	bytes := sha256.Sum256([]byte(content))
	hash := hex.EncodeToString(bytes[:])
	// Upgrade existing data without fetching GitHub or creating fake HTML.
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id) VALUES('public','owner/repo')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 VALUES('owner/repo',$1,$2,$3,$4,now()-interval '1 day')`, renderSource, hash, content, len(content)); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("repeated migration", err)
	}
	store := NewRepository(testutil.GORM(t, pool), renderer.New(), projecttasksdb.NewStore)
	params := getProjectReadmeDetailParams{ProjectID: "owner/repo", RendererVersion: renderer.RendererVersion}
	detail := func() getProjectReadmeDetailRow {
		t.Helper()
		row, err := store.queries.GetProjectReadmeDetail(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	if row := detail(); row.Html.Valid || row.Content != content {
		t.Fatal("migration must preserve raw content and leave render pending", row)
	}
	service := renderreadmes.New(store, renderer.RenderHTML)
	if err := service.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	first := detail()
	if !first.Html.Valid || !strings.Contains(first.Html.String, "<h1") || !strings.Contains(first.Html.String, "/docs/demo.png") {
		t.Fatal("saved Markdown was not backfilled", first)
	}
	if err := service.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if !detail().RenderedAt.Time.Equal(first.RenderedAt.Time) {
		t.Fatal("unchanged render should not be regenerated")
	}
	assertReadmeSummaryTablesRemoved(t, ctx, pool)
	// A security/pipeline version change hides old HTML until it is rebuilt.
	if _, err := pool.Exec(ctx, "UPDATE project_readme_renders SET renderer_version='old-version',html='<script>old</script>'"); err != nil {
		t.Fatal(err)
	}
	if detail().Html.Valid {
		t.Fatal("old renderer output must not be exposed")
	}
	candidates, err := store.queries.ListReadmeRenderCandidates(ctx, renderer.RendererVersion)
	if err != nil || len(candidates) != 1 {
		t.Fatal(candidates, err)
	}
	stale := candidates[0]
	if err := service.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(detail().Html.String, "<script") {
		t.Fatal("old render was not rebuilt")
	}

	// Unchanged Markdown on a new commit must update media URLs and fetched_at.
	reader := &readmeReader{readme: githubapi.README{Content: content, CommitSHA: strings.Repeat("b", 40), Path: "docs/README.md"}}
	sync := syncreadmes.New(store, reader)
	if _, err := pool.Exec(ctx, `UPDATE project_tasks SET next_run_at=now()-interval '1 hour' WHERE task_type='readme'`); err != nil {
		t.Fatal(err)
	}
	if err := sync.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	updated := detail()
	if reader.calls != 1 || !strings.Contains(updated.Html.String, strings.Repeat("b", 40)+"/docs/demo.png") || !updated.FetchedAt.Time.After(first.FetchedAt.Time) {
		t.Fatal("commit-only update was skipped", updated)
	}
	if err := store.SaveRender(ctx, renderreadmes.RenderCandidate{ProjectID: stale.ProjectID, SourceURL: stale.SourceUrl, ContentHash: stale.ContentHash, Content: stale.Content}, "stale output"); err != nil {
		t.Fatal(err)
	}
	if detail().Html.String != updated.Html.String {
		t.Fatal("outdated backfill overwrote a newer snapshot")
	}
	if err := sync.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	assertReadmeSummaryTablesRemoved(t, ctx, pool)
	// Content mismatch must also hide output until a valid render is available.
	if _, err := pool.Exec(ctx, "UPDATE project_readmes SET content_hash=$1", strings.Repeat("c", 64)); err != nil {
		t.Fatal(err)
	}
	if detail().Html.Valid {
		t.Fatal("HTML for a different content hash must not be exposed")
	}
	if _, err := provider.DownTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	if row, err := store.snapshot(ctx, "owner/repo"); err != nil || row.Content != content {
		t.Fatal("rollback must retain Markdown", row, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if err := service.Execute(ctx); err != nil {
		t.Fatal("reupgrade/backfill", err)
	}
}

const renderSource = "https://github.com/owner/repo/blob/0123456789abcdef0123456789abcdef01234567/docs/README.md"
