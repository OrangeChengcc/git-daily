package postgres

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pressly/goose/v3"
)

func TestProjectPathIndexesAndMigrationIntegration(t *testing.T) {
	ctx, db := testutil.Database(t)
	if err := db.Exec(`INSERT INTO projects(visibility,id,github_full_name,stars,synced_at) SELECT 'public', 'fixture/repo-'||n,'fixture/repo-'||n,1,now() FROM generate_series(1,3044) n;
 INSERT INTO projects(visibility,id,github_full_name,stars,synced_at) VALUES('public','old/stable','new/renamed',1,now()),('public','new/renamed','other/path',1,now());
 UPDATE project_tasks SET next_run_at=now()+interval '1 day' WHERE task_type='metadata';
 ANALYZE projects; ANALYZE project_tasks;`).Error; err != nil {
		t.Fatal(err)
	}
	q := newQueries(db)
	byAlias, err := q.GetProjectByPath(ctx, "NEW/RENAMED")
	if err != nil || byAlias.ID != "new/renamed" {
		t.Fatal("stable ID must take precedence over another row's alias", byAlias.ID, err)
	}
	byID, err := q.GetProjectByPath(ctx, "OLD/STABLE")
	if err != nil || byID.ID != "old/stable" {
		t.Fatal("case-insensitive stable lookup failed", byID.ID, err)
	}
	reusable, err := q.GetReusableProjectByPath(ctx, getReusableProjectByPathParams{Repository: "NEW/RENAMED", DueAt: pgtype.Timestamptz{Time: time.Now(), Valid: true}})
	if err != nil || reusable.ID != "old/stable" {
		t.Fatal("current path lookup failed", reusable.ID, err)
	}
	for _, tc := range []struct {
		query   string
		args    []any
		indexes []string
	}{
		{getProjectByPath, []any{sql.Named("p1", "FIXTURE/REPO-1500")}, []string{"projects_lower_id_idx", "projects_lower_github_full_name_idx"}},
		{getReusableProjectByPath, []any{sql.Named("p1", "FIXTURE/REPO-1500"), sql.Named("p2", time.Now())}, []string{"projects_lower_repository_path_idx"}},
	} {
		var plan string
		if err := db.Raw("EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+tc.query, tc.args...).Scan(&plan).Error; err != nil {
			t.Fatal(err)
		}
		for _, index := range tc.indexes {
			if !strings.Contains(plan, index) {
				t.Fatalf("path query did not use %s: %s", index, plan)
			}
		}
		t.Log(plan)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	migrations, err := goose.NewProvider(goose.DialectPostgres, pool, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.DownTo(ctx, 38); err != nil {
		t.Fatal(err)
	}
	var indexes int64
	if err := db.Raw("SELECT count(*) FROM pg_indexes WHERE schemaname=current_schema() AND indexname LIKE 'projects_lower_%'").Scan(&indexes).Error; err != nil || indexes != 0 {
		t.Fatal("downgrade retained path indexes", indexes, err)
	}
	for range 2 {
		if _, err := migrations.Up(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Raw("SELECT count(*) FROM pg_indexes WHERE schemaname=current_schema() AND indexname LIKE 'projects_lower_%'").Scan(&indexes).Error; err != nil || indexes != 3 {
		t.Fatal("upgrade did not restore indexes", indexes, err)
	}
	var count int64
	if err := db.Table("projects").Count(&count).Error; err != nil || count != 3046 {
		t.Fatal("migration changed project data", count, err)
	}
}
