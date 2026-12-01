package favorites

import (
	"context"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/catalog/application/importproject"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"

	postgres "gitdaily/api/internal/contexts/favorites/adapters/outbound/postgres"

	"gitdaily/api/internal/contexts/favorites/application/syncfavorites"
	"gitdaily/api/internal/contexts/favorites/application/userlock"
	"gitdaily/api/internal/testutil"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestFavoritesImportReusesExistingMetadataIntegration(t *testing.T) {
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
	schema := fmt.Sprintf("gitdaily_favorite_metadata_%d", time.Now().UnixNano())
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
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	repo := githubapi.Repository{ID: 42, FullName: "owner/repo", Name: "repo", Topics: []string{}, Visibility: "public"}
	stars, forks, subscribers := int64(500), int64(10), int64(7)
	repo.Stars, repo.Forks, repo.SubscribersCount = &stars, &forks, &subscribers
	projectRepo := projectsdb.NewRepository(testutil.GORM(t, pool), projecttasksdb.NewStore)
	if _, err := importproject.New(projectRepo).Execute(ctx, repo); err != nil {
		t.Fatal(err)
	}
	syncer := syncfavorites.New(postgres.NewRepository(testutil.GORM(t, pool)), nil, projectRepo, nil, &userlock.Locker{})
	var before string
	if err := pool.QueryRow(ctx, "SELECT xmin::text FROM projects WHERE id='owner/repo'").Scan(&before); err != nil {
		t.Fatal(err)
	}
	preview := repo
	preview.SubscribersCount = nil
	preview.Name = "incomplete preview"
	id, err := syncer.EnsureProject(ctx, preview)
	if err != nil || id != "owner/repo" {
		t.Fatal(id, err)
	}
	var after string
	if err := pool.QueryRow(ctx, "SELECT xmin::text FROM projects WHERE id='owner/repo'").Scan(&after); err != nil || after != before {
		t.Fatal("existing favorite must not rewrite metadata", before, after, err)
	}
	preview.ID, preview.FullName = 43, "new/favorite"
	id, err = syncer.EnsureProject(ctx, preview)
	if err != nil || id != "new/favorite" {
		t.Fatal(id, err)
	}
	var checked *time.Time
	var next time.Time
	if err := pool.QueryRow(ctx, "SELECT last_succeeded_at,next_run_at FROM project_tasks WHERE task_type='metadata' AND project_id=$1", id).Scan(&checked, &next); err != nil || checked != nil || next.After(time.Now()) {
		t.Fatal("new favorite needs full metadata check", checked, next, err)
	}
	var readmeTasks int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM project_tasks WHERE task_type='readme' AND project_id=$1", id).Scan(&readmeTasks); err != nil || readmeTasks != 1 {
		t.Fatal("new favorite needs README task", readmeTasks, err)
	}
	// A reused old repository path must never be mistaken for the known ID.
	preview.ID, preview.FullName = 999, "owner/repo"
	if _, err := syncer.EnsureProject(ctx, preview); err == nil {
		t.Fatal("different GitHub ID must not overwrite a reused path")
	}
}
