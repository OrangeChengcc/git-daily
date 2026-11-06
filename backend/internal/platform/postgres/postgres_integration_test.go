package postgres_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"gitdaily/api/internal/platform/postgres"
	"gitdaily/api/internal/testutil"
)

func TestSessionLockDiscardsConnectionAfterFailedUnlock(t *testing.T) {
	ctx, database := testutil.Database(t)
	// With one connection, an unlock failure would poison all future workers if
	// the locked session were returned to the pool.
	pool, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	var pid int
	if err := database.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
		t.Fatal(err)
	}
	release, acquired, err := postgres.TrySessionLock(ctx, database, 714203590)
	if err != nil || !acquired {
		t.Fatal("acquire session lock", acquired, err)
	}
	// Terminating only the fixture connection makes the release query fail,
	// exercising the physical-connection discard path.
	admin, err := sql.Open("pgx", os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.ExecContext(ctx, "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	release()
	release() // Cleanup is idempotent.
	releaseAgain, acquired, err := postgres.TrySessionLock(ctx, database, 714203590)
	if err != nil || !acquired {
		t.Fatal("a replacement connection must be able to acquire the lock", acquired, err)
	}
	releaseAgain()
	if err := postgres.Ping(ctx, database); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := database.WithContext(cancelled).Exec("SELECT 1").Error; err == nil {
		t.Fatal("GORM must propagate request cancellation")
	}
}
