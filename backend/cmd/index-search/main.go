package main

import (
	"context"
	"fmt"
	"gitdaily/api/internal/config"
	"gitdaily/api/internal/platform/postgres"
	riverjobs "gitdaily/api/internal/scheduling/projecttasks/adapters/river"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("search indexing stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer postgres.Close(pool)
	if cfg.EmbeddingAPIKey == "" {
		return fmt.Errorf("EMBEDDING_API_KEY is required for search indexing")
	}
	sqlDB, err := pool.DB()
	if err != nil {
		return err
	}
	return riverjobs.EnqueueTrigger(ctx, sqlDB, riverjobs.TriggerSearch)
}
