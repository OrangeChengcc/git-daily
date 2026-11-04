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

func TestReadmeSyncStateMigration(t *testing.T) {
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
	schema := fmt.Sprintf("gitdaily_readme_schedule_test_%d", time.Now().UnixNano())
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
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	scalar := func(query string) string {
		t.Helper()
		var value string
		if err := database.QueryRowContext(ctx, query).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if _, err := provider.UpTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO projects(id,github_name) VALUES ('test/existing','existing'),('test/new','new')`)
	exec(`INSERT INTO project_enrichments(project_id,description) VALUES ('test/existing','saved introduction')`)
	exec(`INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 VALUES ('test/existing','https://github.com/test/existing/blob/main/README.md',repeat('a',64),'saved README',12,now())`)
	const snapshotQuery = `SELECT jsonb_build_object(
 'projects',(SELECT jsonb_agg(to_jsonb(p) ORDER BY id) FROM projects p),
 'introductions',(SELECT jsonb_agg(to_jsonb(e) ORDER BY project_id) FROM project_enrichments e),
 'readmes',(SELECT jsonb_agg(to_jsonb(r) ORDER BY project_id) FROM project_readmes r))::text`
	before := scalar(snapshotQuery)
	for range 2 {
		if _, err := provider.UpTo(ctx, 19); err != nil {
			t.Fatal("upgrade and repeat migration", err)
		}
	}
	if scalar(snapshotQuery) != before || scalar(`SELECT count(*)::text FROM project_readme_sync_state`) != "0" {
		t.Fatal("migration must preserve existing data and create an empty state table")
	}
	if scalar(`SELECT (to_regclass(current_schema() || '.project_readme_sync_state_due_idx') IS NOT NULL)::text`) != "true" {
		t.Fatal("due checks need the scheduling index")
	}
	// A project can be scheduled before any README has been fetched successfully.
	exec(`INSERT INTO project_readme_sync_state(project_id) VALUES ('test/new')`)
	if scalar(`SELECT (last_checked_at IS NULL AND failure_count=0 AND next_check_at<=now())::text FROM project_readme_sync_state WHERE project_id='test/new'`) != "true" {
		t.Fatal("new state must be immediately due, unchecked and without failures")
	}
	exec(`INSERT INTO project_readme_sync_state(project_id,next_check_at,last_checked_at,failure_count)
 VALUES ('test/existing',now()+interval '7 days',now(),2)`)
	if scalar(`SELECT string_agg(project_id,',' ORDER BY next_check_at,project_id) FROM project_readme_sync_state WHERE next_check_at<=now()`) != "test/new" {
		t.Fatal("future checks must not be selected as due")
	}
	for _, tc := range []struct {
		name, query, code string
	}{
		{"duplicate project", `INSERT INTO project_readme_sync_state(project_id) VALUES ('test/new')`, "23505"},
		{"unknown project", `INSERT INTO project_readme_sync_state(project_id) VALUES ('test/missing')`, "23503"},
		{"negative failures", `UPDATE project_readme_sync_state SET failure_count=-1 WHERE project_id='test/new'`, "23514"},
		{"missing due time", `UPDATE project_readme_sync_state SET next_check_at=NULL WHERE project_id='test/new'`, "23502"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := database.ExecContext(ctx, tc.query)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
				t.Fatalf("expected SQLSTATE %s, got %v", tc.code, err)
			}
		})
	}
	if _, err := provider.DownTo(ctx, 18); err != nil {
		t.Fatal("rollback scheduling table", err)
	}
	if scalar(snapshotQuery) != before || scalar(`SELECT (to_regclass(current_schema() || '.project_readme_sync_state') IS NULL)::text`) != "true" {
		t.Fatal("rollback must only remove scheduling state")
	}
	if _, err := provider.UpTo(ctx, 19); err != nil {
		t.Fatal("reapply migration", err)
	}
	exec(`INSERT INTO project_readme_sync_state(project_id) VALUES ('test/new')`)
	exec(`DELETE FROM projects WHERE id='test/new'`)
	if scalar(`SELECT count(*)::text FROM project_readme_sync_state WHERE project_id='test/new'`) != "0" {
		t.Fatal("project deletion must cascade to scheduling state")
	}
	if scalar(`SELECT description FROM project_enrichments WHERE project_id='test/existing'`) != "saved introduction" {
		t.Fatal("scheduling state must remain independent of project introductions")
	}
}
