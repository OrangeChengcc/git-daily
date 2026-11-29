package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// StringArray is a text[] column value for GORM models backed by pgx.
type StringArray []string

func (a StringArray) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	return "{" + joinQuoted(a) + "}", nil
}

func (a *StringArray) Scan(value any) error {
	text, ok := value.(string)
	if !ok {
		if value == nil {
			*a = nil
			return nil
		}
		return fmt.Errorf("unsupported array value %T", value)
	}
	*a = parseQuoted(strings.Trim(text, "{}"))
	return nil
}

func joinQuoted(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		escaped := strings.ReplaceAll(item, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		quoted[i] = `"` + escaped + `"`
	}
	return strings.Join(quoted, ",")
}

func parseQuoted(text string) []string {
	if text == "" {
		return []string{}
	}
	var items []string
	var current strings.Builder
	inQuotes, escaped := false, false
	for _, char := range text {
		switch {
		case escaped:
			current.WriteRune(char)
			escaped = false
		case char == '\\' && inQuotes:
			escaped = true
		case char == '"':
			inQuotes = !inQuotes
		case char == ',' && !inQuotes:
			items = append(items, current.String())
			current.Reset()
		default:
			current.WriteRune(char)
		}
	}
	items = append(items, current.String())
	return items
}

// FromSQLDB shares an existing database/sql pool without taking ownership of it.
// Goose remains responsible for schema changes; GORM never runs AutoMigrate.
func FromSQLDB(pool *sql.DB) (*gorm.DB, error) {
	return gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
		Logger:                 logger.Default.LogMode(logger.Silent),
	})
}

func Open(ctx context.Context, databaseURL string) (*gorm.DB, error) {
	return OpenWithMaxOpenConns(ctx, databaseURL, 10)
}

// OpenWithMaxOpenConns creates an independently managed pool. The API and
// background schedulers use separate pools so a long upstream sync cannot
// consume connections needed by HTTP requests.
func OpenWithMaxOpenConns(ctx context.Context, databaseURL string, maxOpen int) (*gorm.DB, error) {
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_URL")
	}
	config.ConnectTimeout = 5 * time.Second
	pool := stdlib.OpenDB(*config)
	database, err := FromSQLDB(pool)
	if err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("create PostgreSQL connection")
	}
	if maxOpen < 1 {
		maxOpen = 1
	}
	pool.SetMaxOpenConns(maxOpen)
	pool.SetMaxIdleConns(maxOpen)
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.PingContext(checkCtx); err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("PostgreSQL unavailable; start dependencies and run make db-init")
	}
	return database, nil
}

func Close(database *gorm.DB) error {
	pool, err := database.DB()
	if err != nil {
		return err
	}
	return pool.Close()
}

func Ping(ctx context.Context, database *gorm.DB) error {
	pool, err := database.DB()
	if err != nil {
		return err
	}
	return pool.PingContext(ctx)
}

// TrySessionLock pins one physical connection until release. A failed unlock
// discards it, preventing an advisory lock leaking back into the shared pool.
func TrySessionLock(ctx context.Context, database *gorm.DB, lockID int32) (func(), bool, error) {
	pool, err := database.DB()
	if err != nil {
		return nil, false, err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	discard := func() {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		_ = conn.Close()
	}
	var acquired bool
	err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(hashtext(current_schema()), $1::integer)", lockID).Scan(&acquired)
	if err != nil {
		discard()
		return nil, false, err
	}
	if !acquired {
		_ = conn.Close()
		return nil, false, nil
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var released bool
			err := conn.QueryRowContext(releaseCtx, "SELECT pg_advisory_unlock(hashtext(current_schema()), $1::integer)", lockID).Scan(&released)
			if err != nil || !released {
				discard()
				return
			}
			_ = conn.Close()
		})
	}, true, nil
}
