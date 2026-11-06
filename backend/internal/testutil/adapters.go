// Package testutil adapts existing behavior fixtures to production transports.
package testutil

import (
	"net/http"
	"testing"

	"gitdaily/api/internal/platform/postgres"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/gorm"
)

func HTTP(handler gin.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, _ := gin.CreateTestContext(w)
		c.Request = r
		handler(c)
		c.Writer.WriteHeaderNow()
	}
}

// GORM shares a fixture's isolated schema and pool, including connection failures.
func GORM(t *testing.T, pool *pgxpool.Pool) *gorm.DB {
	t.Helper()
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := postgres.FromSQLDB(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	return database
}
