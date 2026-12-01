package redis

import (
	"context"
	"fmt"
	catalogdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/catalog/application/importproject"
	postgres "gitdaily/api/internal/contexts/discovery/adapters/outbound/postgres/top100"
	"gitdaily/api/internal/contexts/discovery/application/synctop100"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"gitdaily/api/internal/testutil"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestTop100RedisPostgresIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; test uses an isolated schema")
	}
	_, _, boards := top100TestRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("gitdaily_top100_read_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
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
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO projects(id,github_id,github_full_name,stars) VALUES ('stable/original',1,'old/path',3),('unlisted/popular',9999,'unlisted/popular',2000000)`)
	exec(`UPDATE projects SET description='preserved introduction' WHERE id='stable/original'`)
	db := testutil.GORM(t, pool)
	catalog := catalogdb.NewRepository(db, projecttasksdb.NewStore)
	store := postgres.NewRepository(db, catalog)
	client := &fakeTop100Client{result: top100Fixture()}
	service := synctop100.New(store, importproject.New(catalog), client, boards, nil)
	service.ConfigureTiming(nil, 0)
	if err := service.Sync(ctx, false); err != nil {
		t.Fatal(err)
	}
	board, err := service.Query().List(ctx, 1)
	if err != nil || len(board.Projects) != 20 || board.Total != 100 || board.UpdatedAt == nil || board.Unavailable {
		t.Fatal("must publish and page complete global board", board, err)
	}
	first := board.Projects[0]
	if first.ID != "stable/original" || first.FullName == nil || *first.FullName != "source/repo1" || first.Description != "preserved introduction" || !first.Fork || !board.Projects[1].Archived {
		t.Fatal("must resolve stable IDs, preserve app content and include global archived/fork entries", first)
	}
	last, err := service.Query().List(ctx, 5)
	if err != nil || len(last.Projects) != 20 || last.Projects[0].Rank != 81 || last.Projects[19].Rank != 100 {
		t.Fatal("last page must contain ranks 81 through 100", last, err)
	}
	// Project updates must appear without changing the weekly board or its ordering.
	exec(`UPDATE projects SET stars=1,github_name='new-name',github_full_name='new/path' WHERE id='stable/original'`)
	exec(`UPDATE projects SET description='new introduction' WHERE id='stable/original'`)
	updated, err := service.Query().List(ctx, 1)
	if err != nil || updated.Projects[0].ID != "stable/original" || *updated.Projects[0].Stars != 1 || *updated.Projects[0].GitHubName != "new-name" || updated.Projects[0].Description != "new introduction" || !updated.UpdatedAt.Equal(*board.UpdatedAt) {
		t.Fatal("reads must join current metadata without sorting by current stars", updated, err)
	}

	// Only Redis owns rankings; there must be no SQL ranking tables after migration.
	var absent bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('top100_entries') IS NULL AND to_regclass('top100_snapshots') IS NULL`).Scan(&absent); err != nil || !absent {
		t.Fatal("ranking tables must be absent", absent, err)
	}
	// Successful replacement changes IDs and acquisition time atomically.
	next, err := boards.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(next.ProjectIDs)-1; i < j; i, j = i+1, j-1 {
		next.ProjectIDs[i], next.ProjectIDs[j] = next.ProjectIDs[j], next.ProjectIDs[i]
	}
	next.FetchedAt = board.UpdatedAt.Add(7 * 24 * time.Hour)
	if err := boards.Save(ctx, next); err != nil {
		t.Fatal(err)
	}
	replaced, err := service.Query().List(ctx, 1)
	if err != nil || len(replaced.Projects) != 20 || !replaced.UpdatedAt.Equal(next.FetchedAt) || *replaced.Projects[0].FullName != "source/repo100" {
		t.Fatal("must use new Redis ranking", replaced, err)
	}
	// Shared advisory locks coordinate different DB connections/instances.
	release, acquired, err := store.TryTop100SyncLock(ctx)
	if err != nil || !acquired {
		t.Fatal("lock acquisition", err)
	}
	_, second, err := store.TryTop100SyncLock(ctx)
	if err != nil || second {
		t.Fatal("another worker must not acquire held lock", err)
	}
	release()
	client.result.Items = client.result.Items[:99]
	if err := service.Sync(ctx, true); err == nil {
		t.Fatal("short source response must preserve prior board")
	}
	latest, err := boards.Load(ctx)
	if err != nil || !latest.FetchedAt.Equal(next.FetchedAt) {
		t.Fatal("failed sync must leave current successful board intact", latest, err)
	}
}
