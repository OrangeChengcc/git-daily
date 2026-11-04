package projects

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestTop100PostgresIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; test uses an isolated schema")
	}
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
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("../../../database/schema"))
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
	exec(`INSERT INTO project_enrichments(project_id,description) VALUES ('stable/original','preserved introduction')`)
	exec(`INSERT INTO tags(slug,name) VALUES ('test','preserved tag')`)
	exec(`INSERT INTO project_tags(project_id,tag_id) SELECT 'stable/original',id FROM tags WHERE slug='test'`)
	store := NewRepository(pool)
	client := &fakeTop100Client{result: top100Fixture()}
	service := NewTop100Service(store, client, nil)
	service.requestInterval = 0
	if err := service.Sync(ctx, false); err != nil {
		t.Fatal(err)
	}
	board, err := service.List(ctx, 1)
	if err != nil || len(board.Projects) != 20 || board.Total != 100 || board.SnapshotID == nil || board.Unavailable {
		t.Fatal("must publish and page complete global board", board, err)
	}
	first := board.Projects[0]
	if first.ID != "stable/original" || first.FullName == nil || *first.FullName != "source/repo1" || first.Description != "preserved introduction" || len(first.Tags) != 1 || !first.Fork || !board.Projects[1].Archived {
		t.Fatal("must resolve stable IDs, preserve app content and include global archived/fork entries", first)
	}
	last, err := service.List(ctx, 5)
	if err != nil || len(last.Projects) != 20 || last.Projects[0].Rank != 81 || last.Projects[19].Rank != 100 {
		t.Fatal("last page must contain ranks 81 through 100", last, err)
	}
	// Project updates must appear without changing the weekly board or its ordering.
	exec(`UPDATE projects SET stars=1,github_name='new-name',github_full_name='new/path' WHERE id='stable/original'`)
	exec(`UPDATE project_enrichments SET description='new introduction' WHERE project_id='stable/original'`)
	updated, err := service.List(ctx, 1)
	if err != nil || updated.Projects[0].ID != "stable/original" || *updated.Projects[0].Stars != 1 || *updated.Projects[0].GitHubName != "new-name" || updated.Projects[0].Description != "new introduction" || *updated.SnapshotID != *board.SnapshotID {
		t.Fatal("reads must join current metadata without sorting by current stars", updated, err)
	}

	// A failed final entry must roll back the entire new snapshot.
	ids := make([]int64, 100)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	ids[99] = 999999
	if err := store.PublishTop100(ctx, ids, time.Now()); err == nil {
		t.Fatal("unknown project must fail publication")
	}
	var snapshots, entries int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM top100_snapshots),(SELECT count(*) FROM top100_entries)`).Scan(&snapshots, &entries); err != nil || snapshots != 1 || entries != 100 {
		t.Fatal("failed publication must not leak partial rows", snapshots, entries, err)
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
	latest, err := store.LatestTop100Snapshot(ctx)
	if err != nil || latest.ID != *board.SnapshotID {
		t.Fatal("failed sync must leave latest successful snapshot intact", latest, err)
	}
}
