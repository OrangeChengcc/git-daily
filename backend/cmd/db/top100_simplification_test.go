package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestTop100SimplificationMigration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; all test data uses isolated schemas")
	}
	for _, mode := range []string{"published", "empty", "unpublished"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			admin, err := pgx.Connect(ctx, databaseURL)
			if err != nil {
				t.Fatal(err)
			}
			defer admin.Close(context.Background())
			schema := fmt.Sprintf("gitdaily_top100_migration_%d", time.Now().UnixNano())
			quoted := pgx.Identifier{schema}.Sanitize()
			if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
					t.Error(err)
				}
			}()
			cfg, err := pgx.ParseConfig(databaseURL)
			if err != nil {
				t.Fatal(err)
			}
			cfg.RuntimeParams["search_path"] = schema
			db := stdlib.OpenDB(*cfg)
			defer db.Close()
			provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../../database/schema"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := provider.UpTo(ctx, 26); err != nil {
				t.Fatal(err)
			}
			exec := func(query string) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query); err != nil {
					t.Fatal(err)
				}
			}
			exec(`INSERT INTO projects(id,github_id,stars) SELECT 'test/'||n,n,1000-n FROM generate_series(1,100) n`)
			if mode == "published" {
				// Same publication time: the higher ID must win; a later draft is ignored.
				exec(`INSERT INTO top100_snapshots(source,project_count,fetched_at,published_at) VALUES
				('old',100,'2026-10-20T00:00:00Z','2026-11-01T00:00:00Z'),('current',100,'2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')`)
				exec(`INSERT INTO top100_entries SELECT 1,n,'test/'||(101-n) FROM generate_series(1,100) n`)
				exec(`INSERT INTO top100_entries SELECT 2,n,'test/'||n FROM generate_series(1,100) n`)
			}
			if mode != "empty" {
				exec(`WITH draft AS (INSERT INTO top100_snapshots(source,project_count,fetched_at) VALUES ('draft',1,'2026-11-02T00:00:00Z') RETURNING id)
				INSERT INTO top100_entries SELECT id,1,'test/100' FROM draft`)
			}
			if _, err := provider.UpTo(ctx, 27); err != nil {
				t.Fatal(err)
			}
			assertBoard := func() {
				t.Helper()
				var count, matching int
				var removed bool
				if err := db.QueryRowContext(ctx, `SELECT count(*),count(*) FILTER (WHERE project_id='test/'||rank AND fetched_at='2026-11-01T00:00:00Z') FROM top100_entries`).Scan(&count, &matching); err != nil {
					t.Fatal(err)
				}
				want := 0
				if mode == "published" {
					want = 100
				}
				if count != want || matching != want {
					t.Fatal("must retain only current ranks and original acquisition time", count, matching)
				}
				if err := db.QueryRowContext(ctx, `SELECT to_regclass('top100_snapshots') IS NULL AND NOT EXISTS (
				SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='top100_entries' AND column_name='snapshot_id')`).Scan(&removed); err != nil || !removed {
					t.Fatal("snapshot table and column must be removed", removed, err)
				}
			}
			assertBoard()
			if _, err := provider.UpTo(ctx, 27); err != nil {
				t.Fatal("repeated migration", err)
			}
			if _, err := provider.Down(ctx); err != nil {
				t.Fatal("restore current board to old structure", err)
			}
			if _, err := provider.UpTo(ctx, 27); err != nil {
				t.Fatal("reapply migration", err)
			}
			assertBoard()
			if _, err := provider.UpTo(ctx, 28); err != nil {
				t.Fatal("remove SQL ranking storage", err)
			}
			var absent bool
			if err := db.QueryRowContext(ctx, `SELECT to_regclass('top100_entries') IS NULL AND to_regclass('top100_snapshots') IS NULL`).Scan(&absent); err != nil || !absent {
				t.Fatal("all ranking tables must be removed", absent, err)
			}
			var projects int
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 100 {
				t.Fatal("dropping ranking must preserve projects", projects, err)
			}
			if _, err := provider.Down(ctx); err != nil {
				t.Fatal("restore ranking structure", err)
			}
			var entries int
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM top100_entries`).Scan(&entries); err != nil || entries != 0 {
				t.Fatal("rollback restores empty structure only", entries, err)
			}
			if _, err := provider.UpTo(ctx, 28); err != nil {
				t.Fatal("reapply removal", err)
			}
		})
	}
}
