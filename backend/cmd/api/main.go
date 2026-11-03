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

	"gitdaily/api/internal/ai"
	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/config"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/github"
	"gitdaily/api/internal/platform/postgres"
	redisplatform "gitdaily/api/internal/platform/redis"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/server"
	"gitdaily/api/internal/site"
	"gitdaily/api/internal/stars"
	"gitdaily/api/internal/statistics"
)

func main() {
	once := flag.Bool("sync-once", false, "synchronize GitHub metadata once and exit")
	starOnce := flag.Bool("sync-stars-once", false, "synchronize GitHub star history once and exit")
	trendingOnce := flag.Bool("sync-trending-once", false, "refresh GitHub Trending website top fifteen and exit")
	flag.Parse()
	if err := run(*once, *starOnce, *trendingOnce); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run(once, starOnce, trendingOnce bool) error {
	if (once && starOnce) || (once && trendingOnce) || (starOnce && trendingOnce) {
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
	_, err = pool.Exec(schemaCtx, "SELECT 1 FROM project_catalog p LEFT JOIN project_enrichments e ON e.project_id = p.id LEFT JOIN project_tags pt ON pt.project_id = p.id LEFT JOIN tags t ON t.id = pt.tag_id LEFT JOIN project_trending_stats s ON s.project_id = p.id LEFT JOIN project_star_history h ON h.project_id = p.id LEFT JOIN user_favorites f ON f.project_id = p.id LEFT JOIN project_readmes r ON r.project_id = p.id LEFT JOIN project_readme_summaries rs ON rs.project_id = p.id LEFT JOIN project_readme_media rm ON rm.project_id = p.id LEFT JOIN project_readme_summary_jobs j ON j.project_id = p.id LEFT JOIN project_search_documents sd ON sd.project_id = p.id LEFT JOIN project_search_index_jobs sj ON sj.project_id = p.id LIMIT 0")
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
	repository := projects.NewRepository(pool)
	client := github.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken)
	projectCache := projects.NewCache(redis, cfg.CacheTTL)
	service := projects.NewService(repository, client, projectCache)
	siteRepository := site.NewService(client, redis)
	trending := projects.NewTrendingService(repository, client, cfg.SyncInterval)
	webClient, err := github.NewTrendingClient("https://github.com", cfg.GitHubWebProxy)
	if err != nil {
		return err
	}
	official := projects.NewOfficialTrendingService(repository, client, webClient, redis, projectCache, cfg.SyncInterval)
	readmeRepository := readme.NewRepository(pool)
	var summarizer readme.Summarizer
	if configured := ai.NewSummarizer(cfg.AIAPIURL, cfg.AIAPIKey, cfg.AIModel); configured != nil {
		summarizer = configured
	}
	readmeService := readme.NewService(readmeRepository, client, summarizer, projectCache)
	readmeHandler := readme.NewHandler(readmeRepository, repository)
	if once {
		return service.Sync(ctx)
	}
	if starOnce {
		return trending.Sync(ctx)
	}
	if trendingOnce {
		return official.Sync(ctx)
	}
	userRepository := auth.NewRepository(pool)
	statsRepository := statistics.NewRepository(pool, redis)
	checkStatsCtx, checkStatsCancel := context.WithTimeout(ctx, 5*time.Second)
	_, err = statsRepository.Get(checkStatsCtx)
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

	workerCtx, stopWorker := context.WithCancel(ctx)
	var workers sync.WaitGroup
	workers.Add(4)
	initialTrendingDone := make(chan struct{})
	go func() {
		defer workers.Done()
		select {
		case <-workerCtx.Done():
			return
		case <-initialTrendingDone:
		}
		service.RunScheduler(workerCtx, cfg.SyncInterval)
	}()
	go func() { defer workers.Done(); official.RunScheduler(workerCtx, initialTrendingDone) }()
	go func() { defer workers.Done(); favoriteSync.RunScheduler(workerCtx, cfg.SyncInterval) }()
	go func() { defer workers.Done(); readmeService.RunScheduler(workerCtx, cfg.SyncInterval) }()
	defer func() { stopWorker(); workers.Wait() }()
	router := server.NewRouter(service, official, siteRepository, func(ctx context.Context) error {
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		return redis.Ping(ctx).Err()
	}, login, favoriteHandler, readmeHandler, stats, repositoryStar)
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
