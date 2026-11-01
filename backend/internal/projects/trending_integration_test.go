package projects

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestTrendingPostgresIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL for isolated-schema PostgreSQL integration")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("gitdaily_trending_test_%d", time.Now().UnixNano())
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
	if _, err := pool.Exec(ctx, `INSERT INTO categories VALUES ('test',1); INSERT INTO projects(id,description,category,visibility,synced_at,stars,github_full_name,github_created_at) VALUES ('stable/repo','keep','test','public',now(),100,'renamed/repo','2020-01-01'),('archived/repo','keep','test','public',now(),500,'archived/repo','2020-01-01'); UPDATE projects SET archived=true WHERE id='archived/repo'`); err != nil {
		t.Fatal(err)
	}
	repository := NewRepository(pool)
	now := time.Date(2026, 10, 31, 15, 0, 0, 0, time.UTC)
	week := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC).Unix()
	history := testStarHistory(week, 6)
	totals, err := calculateStarTotals(history, time.Time{}, now)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := repository.SaveStarHistory(ctx, "stable/repo", history, totals, now); err != nil {
			t.Fatal(err)
		}
	}
	var weeks int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM project_star_history").Scan(&weeks); err != nil || weeks != 6 {
		t.Fatal("refresh must replace weekly rows", weeks, err)
	}
	rows, err := repository.ListTrendingProjects(ctx)
	if err != nil || len(rows) != 1 || rows[0].Project.ID != "stable/repo" || rows[0].ProjectTrendingStat.StarsToday.Int64 != 7 {
		t.Fatal("persisted growth join failed", rows, err)
	}
	if err := repository.MarkStarSyncFailed(ctx, "stable/repo"); err != nil {
		t.Fatal(err)
	}
	rows, err = repository.ListTrendingProjects(ctx)
	if err != nil || len(rows) != 1 || !rows[0].ProjectTrendingStat.SyncFailed || rows[0].ProjectTrendingStat.StarsToday.Int64 != 7 {
		t.Fatal("failure must preserve good totals", rows, err)
	}
	// A later bad weekly row must roll back earlier writes and the summary together.
	bad := testStarHistory(week, 2)
	bad[0].Days[6] = 999
	bad[0].Total = 1020
	bad[1].Days = []int64{0}
	if err := repository.SaveStarHistory(ctx, "stable/repo", bad, totals, now.Add(time.Minute)); err == nil {
		t.Fatal("bad history must reject transaction")
	}
	row, err := db.New(pool).ListTrendingProjects(ctx)
	if err != nil || len(row) != 1 || !row[0].ProjectTrendingStat.CalculatedAt.Time.Equal(now) {
		t.Fatal("failed transaction changed statistics", row, err)
	}
	var latestDay int64
	if err := pool.QueryRow(ctx, "SELECT daily_counts[7] FROM project_star_history WHERE project_id='stable/repo' AND week_start=$1", week).Scan(&latestDay); err != nil || latestDay != 7 {
		t.Fatal("failed transaction left partial weekly history", latestDay, err)
	}
	candidates, err := repository.ListStarSyncCandidates(ctx, time.Now().Add(time.Minute))
	if err != nil || len(candidates) != 1 || candidates[0].GithubFullName.String != "renamed/repo" {
		t.Fatal("candidate filters or current repository path failed", candidates, err)
	}
	release, acquired, err := repository.TryStarSyncLock(ctx)
	if err != nil || !acquired {
		t.Fatal("first star lock failed", err)
	}
	_, second, err := repository.TryStarSyncLock(ctx)
	if err != nil || second {
		t.Fatal("duplicate star lock must fail", err)
	}
	metadataRelease, metadataAcquired, err := repository.TrySyncLock(ctx)
	if err != nil || !metadataAcquired {
		t.Fatal("metadata and star locks must be independent", err)
	}
	metadataRelease()
	release()
}
