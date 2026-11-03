package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestTop100Migration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; all test data is written to an isolated schema")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	schema := fmt.Sprintf("gitdaily_top100_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.RuntimeParams["search_path"] = schema
	database := stdlib.OpenDB(*config)
	defer database.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, database, os.DirFS("../../../database/schema"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 15); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO projects(id, github_name, stars) VALUES ('test/first','first',100), ('test/second','second',50)`)
	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatal("repeat migration:", err)
	}
	var entries, snapshots int
	if err := database.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM top100_entries), (SELECT count(*) FROM top100_snapshots)`).Scan(&entries, &snapshots); err != nil || entries != 0 || snapshots != 0 {
		t.Fatal("migration must create empty ranking tables", entries, snapshots, err)
	}
	var snapshotID int64
	if err := database.QueryRowContext(ctx, `INSERT INTO top100_snapshots(source,project_count,fetched_at,published_at) VALUES ('test',2,now(),now()) RETURNING id`).Scan(&snapshotID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO top100_entries(snapshot_id,rank,project_id) VALUES ($1,1,'test/first'), ($1,2,'test/second')`, snapshotID)
	exec(`INSERT INTO top100_snapshots(source,project_count,fetched_at) VALUES ('test',0,now())`)
	var latestID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM top100_snapshots WHERE published_at IS NOT NULL ORDER BY published_at DESC,id DESC LIMIT 1`).Scan(&latestID); err != nil || latestID != snapshotID {
		t.Fatal("unpublished snapshots must not replace the current board", latestID, err)
	}

	// Metadata changes are visible immediately, without recalculating stored ranks.
	exec(`UPDATE projects SET github_name='renamed', github_full_name='renamed/repository', stars=1 WHERE id='test/first'`)
	exec(`INSERT INTO project_enrichments(project_id,description) VALUES ('test/first','current introduction')`)
	var rank int
	var name, fullName, description string
	var stars int64
	if err := database.QueryRowContext(ctx, `SELECT e.rank,p.github_name,p.github_full_name,p.stars,p.description FROM top100_entries e JOIN project_catalog p ON p.id=e.project_id WHERE e.snapshot_id=$1 ORDER BY e.rank LIMIT 1`, snapshotID).Scan(&rank, &name, &fullName, &stars, &description); err != nil || rank != 1 || name != "renamed" || fullName != "renamed/repository" || stars != 1 || description != "current introduction" {
		t.Fatal("rank must stay fixed while project data stays current", rank, name, fullName, stars, description, err)
	}

	for _, tc := range []struct {
		name, query, code string
		args              []any
	}{
		{"duplicate rank", `INSERT INTO top100_entries VALUES ($1,1,'test/second')`, "23505", []any{snapshotID}},
		{"duplicate project", `INSERT INTO top100_entries VALUES ($1,3,'test/first')`, "23505", []any{snapshotID}},
		{"zero rank", `INSERT INTO top100_entries VALUES ($1,0,'test/first')`, "23514", []any{snapshotID}},
		{"rank over 100", `INSERT INTO top100_entries VALUES ($1,101,'test/first')`, "23514", []any{snapshotID}},
		{"unknown project", `INSERT INTO top100_entries VALUES ($1,3,'test/missing')`, "23503", []any{snapshotID}},
		{"unknown snapshot", `INSERT INTO top100_entries VALUES (999999,1,'test/first')`, "23503", nil},
		{"referenced project deletion", `DELETE FROM projects WHERE id='test/first'`, "23503", nil},
		{"invalid count", `INSERT INTO top100_snapshots(source,project_count,fetched_at) VALUES ('test',101,now())`, "23514", nil},
		{"empty source", `INSERT INTO top100_snapshots(source,project_count,fetched_at) VALUES (' ',0,now())`, "23514", nil},
		{"empty published board", `INSERT INTO top100_snapshots(source,project_count,fetched_at,published_at) VALUES ('test',0,now(),now())`, "23514", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := database.ExecContext(ctx, tc.query, tc.args...)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
				t.Fatalf("expected constraint error %s, got %v", tc.code, err)
			}
		})
	}
	// A repository may appear again in another week's ranking.
	exec(`INSERT INTO top100_snapshots(source,project_count,fetched_at,published_at) VALUES ('test',1,now(),now())`)
	exec(`INSERT INTO top100_entries SELECT id,1,'test/first' FROM top100_snapshots ORDER BY id DESC LIMIT 1`)
	exec(`DELETE FROM top100_snapshots WHERE id=$1`, snapshotID)
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM top100_entries WHERE snapshot_id=$1`, snapshotID).Scan(&entries); err != nil || entries != 0 {
		t.Fatal("snapshot deletion must remove its entries", entries, err)
	}
	if _, err := provider.DownTo(ctx, 15); err != nil {
		t.Fatal("rollback:", err)
	}
	var tablesGone bool
	if err := database.QueryRowContext(ctx, `SELECT to_regclass('top100_entries') IS NULL AND to_regclass('top100_snapshots') IS NULL`).Scan(&tablesGone); err != nil || !tablesGone {
		t.Fatal("rollback must remove ranking tables", err)
	}
	var projects int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 2 {
		t.Fatal("rollback must preserve projects", projects, err)
	}
	if _, err := provider.UpTo(ctx, 16); err != nil {
		t.Fatal("reapply after rollback:", err)
	}
}
