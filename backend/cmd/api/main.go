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

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/config"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/github"
	"gitdaily/api/internal/platform/postgres"
	redisplatform "gitdaily/api/internal/platform/redis"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
	"gitdaily/api/internal/server"
	"gitdaily/api/internal/site"
	"gitdaily/api/internal/stars"
	"gitdaily/api/internal/statistics"
)

func main() {
	once := flag.Bool("sync-once", false, "synchronize GitHub metadata once and exit")
	starOnce := flag.Bool("sync-stars-once", false, "synchronize GitHub star history once and exit")
	trendingOnce := flag.Bool("sync-trending-once", false, "refresh GitHub Trending website top fifteen and exit")
	top100Once := flag.Bool("sync-top100-once", false, "refresh and publish GitHub global Star Top100 once and exit")
	renderOnce := flag.Bool("render-readmes-once", false, "render saved README snapshots to sanitized HTML without upstream requests and exit")
	readmeOnce := flag.Bool("sync-readmes-once", false, "check one due README batch and exit")
	readmeInitial := flag.Bool("initialize-readmes", false, "drain initial README checks, with a 30 minute deadline; safe to rerun")
	flag.Parse()
	if err := run(*once, *starOnce, *trendingOnce, *renderOnce, *top100Once, *readmeOnce, *readmeInitial); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run(once, starOnce, trendingOnce, renderOnce, top100Once, readmeOnce, readmeInitial bool) error {
	modes := 0
	for _, enabled := range []bool{once, starOnce, trendingOnce, renderOnce, top100Once, readmeOnce, readmeInitial} {
		if enabled {
			modes++
		}
	}
	if modes > 1 {
		return fmt.Errorf("choose one synchronization mode")
	}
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
	_, err = pool.Exec(schemaCtx, "SELECT 1 FROM project_catalog p LEFT JOIN project_enrichments e ON e.project_id = p.id LEFT JOIN project_tags pt ON pt.project_id = p.id LEFT JOIN tags t ON t.id = pt.tag_id LEFT JOIN project_trending_stats s ON s.project_id = p.id LEFT JOIN project_star_history h ON h.project_id = p.id LEFT JOIN user_favorites f ON f.project_id = p.id LEFT JOIN project_readmes r ON r.project_id = p.id LEFT JOIN project_readme_media rm ON rm.project_id = p.id LEFT JOIN project_search_documents sd ON sd.project_id = p.id LEFT JOIN project_search_index_jobs sj ON sj.project_id = p.id LIMIT 0")
	cancel()
	if err != nil {
		return fmt.Errorf("database schema unavailable; run make db-init")
	}
	if _, err := pool.Exec(ctx, "SELECT 1 FROM project_readme_renders LIMIT 0"); err != nil {
		return fmt.Errorf("README rendering schema unavailable; run make db-migrate")
	}
	if _, err := pool.Exec(ctx, "SELECT s.next_check_at,c.paused_until FROM project_sync_state s CROSS JOIN github_api_sync_control c LIMIT 0"); err != nil {
		return fmt.Errorf("project sync schema unavailable; run make db-migrate")
	}
	if _, err := pool.Exec(ctx, "SELECT s.status,c.paused_until FROM project_readme_sync_state s CROSS JOIN readme_sync_control c LIMIT 0"); err != nil {
		return fmt.Errorf("README scheduling schema unavailable; run make db-migrate")
	}
	if _, err := pool.Exec(ctx, "SELECT 1 FROM top100_snapshots s LEFT JOIN top100_entries e ON e.snapshot_id = s.id LIMIT 0"); err != nil {
		return fmt.Errorf("Top100 schema unavailable; run make db-migrate")
	}
	redis := redisplatform.NewClient(cfg.RedisAddr, cfg.RedisPassword)
	defer redis.Close()
	pingCtx, pingCancel := context.WithTimeout(ctx, time.Second)
	if err := redis.Ping(pingCtx).Err(); err != nil {
		slog.Warn("Redis unavailable; project reads will use PostgreSQL")
	}
	pingCancel()
	repository := projects.NewRepository(pool)
	repository.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	client := github.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken)
	projectCache := projects.NewCache(redis, cfg.CacheTTL)
	service := projects.NewService(repository, client, projectCache)
	service.Configure(cfg.ProjectBatchSize, cfg.ProjectCheckInterval)
	top100 := projects.NewTop100Service(repository, client, projectCache)
	siteRepository := site.NewService(client, redis)
	trending := projects.NewTrendingService(repository, client, cfg.SyncInterval)
	webClient, err := github.NewTrendingClient("https://github.com", cfg.GitHubWebProxy)
	if err != nil {
		return err
	}
	official := projects.NewOfficialTrendingService(repository, client, webClient, redis, projectCache, cfg.SyncInterval)
	readmeRepository := readme.NewRepository(pool)
	readmeService := readme.NewService(readmeRepository, client)
	readmeService.Configure(cfg.ReadmeBatchSize, cfg.ReadmeCheckInterval)
	readmeHandler := readme.NewHandler(readmeRepository, repository)
	if renderOnce {
		return readmeService.RenderReadmes(ctx)
	}
	if readmeOnce {
		return readmeService.SyncReadmes(ctx)
	}
	if readmeInitial {
		return readmeService.InitializeReadmes(ctx)
	}
	if once {
		return service.Sync(ctx)
	}
	if starOnce {
		return trending.Sync(ctx)
	}
	if trendingOnce {
		return official.Sync(ctx)
	}
	if top100Once {
		return top100.Sync(ctx, true)
	}
	userRepository := auth.NewRepository(pool)
	statsRepository := statistics.NewRepository(pool, redis)
	checkStatsCtx, checkStatsCancel := context.WithTimeout(ctx, 5*time.Second)
	// Validate PostgreSQL directly: a cached snapshot must not hide a missing migration.
	_, err = pool.Exec(checkStatsCtx, "SELECT statistic_date, new_visits, new_registrations FROM site_daily_statistics LIMIT 0")
	checkStatsCancel()
	if err != nil {
		return fmt.Errorf("site statistics schema unavailable; run make db-migrate")
	}
	stats := statistics.NewHandler(statsRepository, cfg.AppBaseURL)
	if cfg.GitHubOAuthClientID != "" {
		checkCtx, checkCancel := context.WithTimeout(ctx, 5*time.Second)
		_, err := pool.Exec(checkCtx, "SELECT u.id FROM users u LEFT JOIN user_github_tokens t ON t.user_id = u.id LIMIT 0")
		checkCancel()
		if err != nil {
			return fmt.Errorf("user schema unavailable; run make db-migrate")
		}
	}
	oauth, err := auth.NewGitHubOAuth(cfg.GitHubOAuthClientID, cfg.GitHubOAuthClientSecret, cfg.GitHubOAuthCallbackURL, cfg.GitHubOAuthProxy)
	if err != nil {
		return err
	}
	var tokenRepository auth.TokenStore
	if cfg.GitHubOAuthClientID != "" {
		if len(cfg.GitHubTokenEncryptionKey) != 32 {
			return fmt.Errorf("GITHUB_TOKEN_ENCRYPTION_KEY is required when GitHub OAuth login is enabled")
		}
		tokenRepository, err = auth.NewTokenRepository(pool, cfg.GitHubTokenEncryptionKey)
		if err != nil {
			return err
		}
	}
	login := auth.NewHandlerWithTokenStore(userRepository, auth.NewRedisStore(redis), oauth, tokenRepository,
		auth.Options{AppBaseURL: cfg.AppBaseURL, SessionTTL: cfg.AuthSessionTTL, Enabled: cfg.GitHubOAuthClientID != "", TrustedProxies: cfg.AuthTrustedProxies})
	favoriteRepository := favorites.NewRepository(pool)
	starClient, err := github.NewStarClient(cfg.GitHubAPIURL, cfg.GitHubOAuthProxy)
	if err != nil {
		return err
	}
	starService := stars.NewService(tokenRepository, oauth, starClient)
	repositoryStar := site.NewStarHandler(login, starService, siteRepository, cfg.AppBaseURL)
	favoriteSync := favorites.NewSyncService(favoriteRepository, starService, repository, projectCache)
	favoriteHandler := favorites.NewHandlerWithSync(favoriteRepository, favoriteSync, login, cfg.AppBaseURL)

	searchService := search.NewService(pool, search.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), redis)
	workerCtx, stopWorker := context.WithCancel(ctx)
	var workers sync.WaitGroup
	workers.Add(5)
	initialTrendingDone := make(chan struct{})
	go func() {
		defer workers.Done()
		select {
		case <-workerCtx.Done():
			return
		case <-initialTrendingDone:
		}
		service.RunScheduler(workerCtx, cfg.ProjectPollInterval)
	}()
	go func() { defer workers.Done(); official.RunScheduler(workerCtx, initialTrendingDone) }()
	go func() { defer workers.Done(); favoriteSync.RunScheduler(workerCtx, cfg.SyncInterval) }()
	go func() { defer workers.Done(); readmeService.RunScheduler(workerCtx, cfg.ReadmePollInterval) }()
	go func() { defer workers.Done(); top100.RunScheduler(workerCtx) }()
	if cfg.EmbeddingAPIKey != "" {
		workers.Add(1)
		go func() { defer workers.Done(); searchService.RunScheduler(workerCtx) }()
	}
	defer func() { stopWorker(); workers.Wait() }()
	router := server.NewRouter(service, official, top100, siteRepository, func(ctx context.Context) error {
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		return redis.Ping(ctx).Err()
	}, login, favoriteHandler, readmeHandler, stats, repositoryStar, searchService)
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
