package statistics

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"gitdaily/api/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestStatisticsPostgresIntegration(t *testing.T) {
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
	schema := pgx.Identifier{fmt.Sprintf("gitdaily_statistics_test_%d", time.Now().UnixNano())}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDB(*config.ConnConfig)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("../../../database/schema"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	if totals, err := repo.Get(ctx); err != nil || totals != (Totals{}) {
		t.Fatal("initial totals", totals, err)
	}
	const duplicate = "c0a039b0-9454-4572-85c4-927fef5e59f5"
	var wg sync.WaitGroup
	errors := make(chan error, 40)
	for i := range 40 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := duplicate
			if i >= 20 {
				id = fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
			}
			if _, err := repo.RecordVisit(ctx, id); err != nil {
				errors <- err
			}
		}(i)
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	totals, err := repo.Get(ctx)
	if err != nil || totals.TotalVisits != 21 || totals.TotalRegisteredUsers != 0 {
		t.Fatal("concurrent counting or deduplication", totals, err)
	}
	var count int64
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM site_visits").Scan(&count); err != nil || count != totals.TotalVisits {
		t.Fatal("event count differs from total", count, err)
	}
	users := auth.NewRepository(pool)
	for range 3 {
		if user, err := users.Upsert(ctx, auth.Profile{ID: 123, Login: "octocat"}); err != nil || user.RegistrationNumber != 1 {
			t.Fatal("registration", user, err)
		}
	}
	totals, err = repo.Get(ctx)
	if err != nil || totals.TotalVisits != 21 || totals.TotalRegisteredUsers != 1 {
		t.Fatal("repeat login changed total", totals, err)
	}
	// If incrementing fails after inserting the event, the entire SQL statement rolls back.
	if _, err := pool.Exec(ctx, "ALTER TABLE site_counters ADD CONSTRAINT test_visit_limit CHECK (name <> 'visits' OR value <= 21)"); err != nil {
		t.Fatal(err)
	}
	const retry = "84ba0ab5-8817-44ed-85fd-3db46910dfff"
	if _, err := repo.RecordVisit(ctx, retry); err == nil {
		t.Fatal("expected injected write failure")
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM site_visits WHERE id=$1::uuid", retry).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed counter increment retained event", count, err)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE site_counters DROP CONSTRAINT test_visit_limit"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		totals, err = repo.RecordVisit(ctx, retry)
		if err != nil || totals.TotalVisits != 22 || totals.TotalRegisteredUsers != 1 {
			t.Fatal("retry lost or duplicated visit", totals, err)
		}
	}
}
