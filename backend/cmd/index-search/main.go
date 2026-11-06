package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gitdaily/api/internal/config"
	"gitdaily/api/internal/platform/postgres"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/search"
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
	return search.NewService(search.NewRepository(pool), search.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), nil, projects.NewRepository(pool)).IndexAll(ctx)
}
