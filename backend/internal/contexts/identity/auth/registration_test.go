package auth

import (
	"context"
	"fmt"
	postgres "gitdaily/api/internal/contexts/identity/auth/adapters/postgres"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"gitdaily/api/internal/testutil"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestRegistrationNumbersIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; test creates an isolated schema")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := pgx.Identifier{fmt.Sprintf("gitdaily_registration_test_%d", time.Now().UnixNano())}.Sanitize()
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
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 6); err != nil {
		t.Fatal(err)
	}
	// Upgrade existing accounts in creation order, regardless of insertion order.
	if _, err := pool.Exec(ctx, `INSERT INTO users (github_id, github_login, created_at) VALUES
	    (102, 'second', '2025-02-01T00:00:00Z'), (101, 'first', '2025-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewRepository(testutil.GORM(t, pool))
	for id := int64(101); id <= 102; id++ {
		user, err := repo.Upsert(ctx, application.Profile{ID: id, Login: "renamed"})
		if err != nil || user.RegistrationNumber != id-100 {
			t.Fatal("migration or returning login changed ordinal", user, err)
		}
	}
	// Different registrations and duplicate first-login callbacks race together.
	var wg sync.WaitGroup
	results := make(chan application.User, 24)
	errors := make(chan error, 24)
	start := make(chan struct{})
	for i := range 24 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			user, err := repo.Upsert(ctx, application.Profile{ID: int64(200 + i%8), Login: "concurrent"})
			if err != nil {
				errors <- err
				return
			}
			results <- user
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	numbers := map[int64]int64{}
	owners := map[int64]int64{}
	for user := range results {
		if old, ok := numbers[user.GitHubID]; ok && old != user.RegistrationNumber {
			t.Fatal("same account received multiple ordinals", old, user)
		}
		if owner, ok := owners[user.RegistrationNumber]; ok && owner != user.GitHubID {
			t.Fatal("ordinal reused", user)
		}
		numbers[user.GitHubID] = user.RegistrationNumber
		owners[user.RegistrationNumber] = user.GitHubID
	}
	if len(numbers) != 8 {
		t.Fatal("registrations missing", numbers)
	}
	for number := int64(3); number <= 10; number++ {
		if _, ok := owners[number]; !ok {
			t.Fatal("registration gap", number)
		}
	}
	var total int64
	if err := pool.QueryRow(ctx, "SELECT COALESCE(sum(new_registrations), 0)::bigint FROM site_daily_statistics").Scan(&total); err != nil || total != 10 {
		t.Fatal("incorrect cumulative registrations", total, err)
	}
	// An insertion failure must roll back its allocated ordinal and counter increment.
	if _, err := repo.Upsert(ctx, application.Profile{ID: 999, Login: ""}); err == nil {
		t.Fatal("invalid profile inserted")
	}
	user, err := repo.Upsert(ctx, application.Profile{ID: 1000, Login: "after-failure"})
	if err != nil || user.RegistrationNumber != 11 {
		t.Fatal("failed registration consumed an ordinal", user, err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM users WHERE github_id=1000"); err != nil {
		t.Fatal(err)
	}
	user, err = repo.Upsert(ctx, application.Profile{ID: 1001, Login: "after-deletion"})
	if err != nil || user.RegistrationNumber != 12 {
		t.Fatal("deleted ordinal reused", user, err)
	}
	if err := pool.QueryRow(ctx, "SELECT COALESCE(sum(new_registrations), 0)::bigint FROM site_daily_statistics").Scan(&total); err != nil || total != 12 {
		t.Fatal("deleted account reduced cumulative registrations", total, err)
	}
}
