package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"gitdaily/api/internal/config"
	"gitdaily/api/internal/github"
	"gitdaily/api/internal/platform/postgres"
	redisplatform "gitdaily/api/internal/platform/redis"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/server"
)

func main() {
	once := flag.Bool("sync-once", false, "synchronize GitHub metadata once and exit")
	flag.Parse()
	if err := run(*once); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run(once bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	schemaCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, err = pool.Exec(schemaCtx, "SELECT 1 FROM projects LIMIT 0")
	cancel()
	if err != nil {
		return fmt.Errorf("database schema unavailable; run make db-init")
	}
	redis := redisplatform.NewClient(cfg.RedisAddr, cfg.RedisPassword)
	defer redis.Close()
	pingCtx, pingCancel := context.WithTimeout(ctx, time.Second)
	if err := redis.Ping(pingCtx).Err(); err != nil {
		slog.Warn("Redis unavailable; project reads will use PostgreSQL")
	}
	pingCancel()
	service := projects.NewService(projects.NewRepository(pool), github.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken), projects.NewCache(redis, cfg.CacheTTL))
	if once {
		return service.Sync(ctx)
	}

	workerCtx, stopWorker := context.WithCancel(ctx)
	var workers sync.WaitGroup
	workers.Add(1)
	go func() { defer workers.Done(); service.RunScheduler(workerCtx, cfg.SyncInterval) }()
	defer func() { stopWorker(); workers.Wait() }()
	router := server.NewRouter(service, func(ctx context.Context) error {
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		return redis.Ping(ctx).Err()
	})
	srv := &http.Server{
		Addr: cfg.HTTPAddr, Handler: router,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	result := make(chan error, 1)
	go func() { slog.Info("API listening", "addr", cfg.HTTPAddr); result <- srv.ListenAndServe() }()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
