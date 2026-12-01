package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"gitdaily/api/internal/config"
	riverjobs "gitdaily/api/internal/scheduling/projecttasks/adapters/river"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	if err := run(); err != nil {
		slog.Error("database command failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	schema := flag.String("schema", "../database/schema", "goose migration directory")
	seeds := flag.String("seeds", "../database/seeds", "seed SQL directory")
	flag.Parse()
	command := flag.Arg(0)
	if command != "init" && command != "migrate" && command != "seed" {
		return fmt.Errorf("usage: db [flags] init|migrate|seed")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	database, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("invalid DATABASE_URL")
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := database.PingContext(ctx); err != nil {
		return fmt.Errorf("PostgreSQL unavailable")
	}
	if command == "init" || command == "migrate" {
		provider, err := goose.NewProvider(goose.DialectPostgres, database, os.DirFS(*schema))
		if err != nil {
			return err
		}
		if _, err := provider.Up(ctx); err != nil {
			return err
		}
		if err := riverjobs.Migrate(ctx, database); err != nil {
			return fmt.Errorf("migrate River: %w", err)
		}
		slog.Info("schema migrations applied")
	}
	if command == "init" || command == "seed" {
		entries, err := os.ReadDir(*seeds)
		if err != nil {
			return err
		}
		tx, err := database.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
				continue
			}
			content, err := os.ReadFile(filepath.Join(*seeds, entry.Name()))
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, string(content)); err != nil {
				return fmt.Errorf("seed %s: %w", entry.Name(), err)
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		slog.Info("seed data applied")
	}
	return nil
}
