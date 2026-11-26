package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"gitdaily/api/internal/platform/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

// Database opens production GORM connections against a unique schema and applies
// migrations only after asserting the connection's current schema.
func Database(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; uses an isolated schema")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	schema := fmt.Sprintf("gitdaily_gorm_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	parsedURL, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("invalid TEST_DATABASE_URL")
	}
	params := parsedURL.Query()
	params.Set("search_path", schema)
	parsedURL.RawQuery = params.Encode()
	database, err := postgres.Open(ctx, parsedURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = postgres.Close(database) })
	pool, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	var currentSchema string
	if err := database.Raw("SELECT current_schema()").Scan(&currentSchema).Error; err != nil || currentSchema != schema {
		t.Fatal("test connection must use its isolated schema", currentSchema, err)
	}
	migrationPath := DatabaseFiles("schema")
	provider, err := goose.NewProvider(goose.DialectPostgres, pool, os.DirFS(migrationPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	return ctx, database
}

// DatabaseFiles locates migrations and fixtures independently of the calling package.
func DatabaseFiles(parts ...string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(append([]string{filepath.Dir(file), "../../../database"}, parts...)...)
}
