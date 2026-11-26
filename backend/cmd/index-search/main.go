package main

import (
	"context"
	"gitdaily/api/internal/config"
	projectsdb "gitdaily/api/internal/contexts/catalog/projects/adapters/postgres"
	searchdb "gitdaily/api/internal/contexts/search/search/adapters/postgres"
	searchclient "gitdaily/api/internal/contexts/search/search/adapters/upstream"
	searchapp "gitdaily/api/internal/contexts/search/search/application"
	"gitdaily/api/internal/platform/postgres"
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
	return searchapp.NewService(searchdb.NewRepository(pool), searchclient.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), nil, projectsdb.NewRepository(pool)).IndexAll(ctx)
}
