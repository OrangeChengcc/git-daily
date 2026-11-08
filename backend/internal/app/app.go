package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/config"
	projectdaily "gitdaily/api/internal/daily"
	"gitdaily/api/internal/description"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/github"
	"gitdaily/api/internal/httpx"
	"gitdaily/api/internal/platform/postgres"
	redisplatform "gitdaily/api/internal/platform/redis"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/ratelimit"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
	"gitdaily/api/internal/server"
	"gitdaily/api/internal/site"
	"gitdaily/api/internal/stars"
	"gitdaily/api/internal/statistics"
	projecttop100 "gitdaily/api/internal/top100"
	projecttrending "gitdaily/api/internal/trending"
)

// Mode selects a one-shot use case; the zero value starts HTTP and background jobs.
type Mode struct {
	SyncProjects         bool
	SyncTrending         bool
	RenderReadmes        bool
	SyncTop100           bool
	SyncReadmes          bool
	InitializeReadmes    bool
	GenerateDaily        bool
	GenerateDescriptions bool
	IndexSearch          bool
}

func Run(ctx context.Context, cfg config.Config, mode Mode) error {
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer postgres.Close(pool)
	schemaCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = pool.WithContext(schemaCtx).Exec("SELECT 1 FROM projects p LEFT JOIN user_favorites f ON f.project_id = p.id LEFT JOIN project_readmes r ON r.project_id = p.id LEFT JOIN project_readme_media rm ON rm.project_id = p.id LEFT JOIN project_search_documents sd ON sd.project_id = p.id LEFT JOIN project_tasks t ON t.project_id = p.id LIMIT 0").Error
	cancel()
	if err != nil {
		return fmt.Errorf("database schema unavailable; run make db-init")
	}
	if err := pool.WithContext(ctx).Exec("SELECT t.status, t.next_run_at, t.lease_until, t.claim_token, t.requested_seq, p.description FROM project_tasks t JOIN projects p ON p.id=t.project_id LIMIT 0").Error; err != nil {
		return fmt.Errorf("project task schema unavailable; run make db-migrate")
	}
	if err := pool.WithContext(ctx).Exec("SELECT 1 FROM project_readme_renders LIMIT 0").Error; err != nil {
		return fmt.Errorf("README rendering schema unavailable; run make db-migrate")
	}
	var visibilityTriggers int64
	if err := pool.WithContext(ctx).Raw("SELECT count(*) FROM pg_trigger WHERE NOT tgisinternal AND ((tgrelid=to_regclass('projects') AND tgname='projects_visibility_boundary') OR (tgrelid IN (to_regclass('project_readmes'),to_regclass('project_readme_renders'),to_regclass('project_readme_media'),to_regclass('project_search_documents')) AND tgname IN ('public_readmes','public_renders','public_media','public_search')))").Scan(&visibilityTriggers).Error; err != nil || visibilityTriggers != 5 {
		return fmt.Errorf("public visibility boundary unavailable; run make db-migrate")
	}
	redis := redisplatform.NewClient(cfg.RedisAddr, cfg.RedisPassword)
	defer redis.Close()
	pingCtx, pingCancel := context.WithTimeout(ctx, time.Second)
	if err := redis.Ping(pingCtx).Err(); err != nil {
		slog.Warn("Redis unavailable; HTTP quotas and writes will fail closed")
	}
	pingCancel()
	repository := projects.NewRepository(pool)
	repository.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	client := github.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken)
	projectCache := projects.NewCache(redis, cfg.CacheTTL)
	service := projects.NewService(repository, client, projectCache)
	service.Configure(cfg.ProjectBatchSize, cfg.ProjectCheckInterval)
	trendingCache := projecttrending.NewTrendingCache(redis)
	var descriptionGenerator description.DescriptionGenerator
	if cfg.DescriptionAPIKey != "" {
		descriptionGenerator = description.NewClient(cfg.DescriptionAPIURL, cfg.DescriptionAPIKey, cfg.DescriptionModel)
	}
	descriptionService := description.NewService(description.NewRepository(pool), descriptionGenerator, projectCache)
	descriptionService.Configure(cfg.DescriptionBatchSize)
	top100Repository := projecttop100.NewRepository(pool, repository)
	limiter := ratelimit.New(redis)
	searchService := search.NewService(search.NewRepository(pool), search.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), search.NewCache(redis), repository)
	searchService.UseEmbeddingBudget(limiter)
	if mode.IndexSearch {
		if cfg.EmbeddingAPIKey == "" {
			return fmt.Errorf("EMBEDDING_API_KEY is required for search indexing")
		}
		_, err := searchService.ProcessBatch(ctx)
		return err
	}

	top100 := projecttop100.NewTop100Service(top100Repository, client, projecttop100.NewRedisStore(redis), projectCache)
	daily := projectdaily.NewDailyService(projectdaily.NewRepository(pool), projectdaily.NewDailyCache(redis, cfg.DailyCacheTTL, cfg.DailyNegativeCacheTTL), cfg.DailyStartDate, cfg.DailyCount)
	if mode.GenerateDaily {
		if err := pool.WithContext(ctx).Exec("SELECT 1 FROM daily_recommendations LIMIT 0").Error; err != nil {
			return fmt.Errorf("daily recommendation schema unavailable; run make db-migrate")
		}
		_, err := daily.GenerateToday(ctx)
		return err
	}
	if mode.GenerateDescriptions {
		if descriptionGenerator == nil {
			return fmt.Errorf("DESCRIPTION_API_KEY is required for description generation")
		}
		_, err := descriptionService.ProcessBatch(ctx)
		return err
	}
	siteRepository := site.NewService(client, site.NewCache(redis))
	webClient, err := github.NewTrendingClient("https://github.com", cfg.GitHubWebProxy)
	if err != nil {
		return err
	}
	trendingRepository := projecttrending.NewRepository(pool, repository)
	official := projecttrending.NewOfficialTrendingService(trendingRepository, client, webClient, trendingCache, projectCache, cfg.SyncInterval)
	readmeRepository := readme.NewRepository(pool)
	readmeService := readme.NewService(readmeRepository, client, repository)
	readmeService.Configure(cfg.ReadmeBatchSize, cfg.ReadmeCheckInterval)
	configureGitHubPause(client, service, readmeService, official, top100)
	readmeHandler := readme.NewHandler(readmeService)
	if mode.RenderReadmes {
		return readmeService.RenderReadmes(ctx)
	}
	if mode.SyncReadmes {
		return readmeService.SyncReadmes(ctx)
	}
	if mode.InitializeReadmes {
		return readmeService.InitializeReadmes(ctx)
	}
	if mode.SyncProjects {
		return service.Sync(ctx)
	}
	if mode.SyncTrending {
		return official.Sync(ctx)
	}
	if mode.SyncTop100 {
		return top100.Sync(ctx, true)
	}
	userRepository := auth.NewRepository(pool)
	statsRepository := statistics.NewRepository(pool)
	checkStatsCtx, checkStatsCancel := context.WithTimeout(ctx, 5*time.Second)
	// Validate PostgreSQL directly: a cached snapshot must not hide a missing migration.
	err = pool.WithContext(checkStatsCtx).Exec("SELECT statistic_date, new_visits, new_registrations FROM site_daily_statistics LIMIT 0").Error
	checkStatsCancel()
	if err != nil {
		return fmt.Errorf("site statistics schema unavailable; run make db-migrate")
	}
	stats := statistics.NewHandler(statistics.NewService(statsRepository, statistics.NewRedisDeduplicator(redis), statistics.NewRedisCache(redis)), cfg.AppBaseURL)
	if len(cfg.VisitSigningKey) > 0 {
		stats.UseSigningKey(cfg.VisitSigningKey)
	}
	if cfg.GitHubOAuthClientID != "" {
		checkCtx, checkCancel := context.WithTimeout(ctx, 5*time.Second)
		err := pool.WithContext(checkCtx).Exec("SELECT u.id FROM users u LEFT JOIN user_github_tokens t ON t.user_id = u.id LIMIT 0").Error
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
	loginService := auth.NewService(userRepository, auth.NewRedisStore(redis), oauth, tokenRepository, cfg.AuthSessionTTL)
	login := auth.NewHandler(loginService,
		auth.Options{AppBaseURL: cfg.AppBaseURL, SessionTTL: cfg.AuthSessionTTL, Enabled: cfg.GitHubOAuthClientID != "", TrustedProxies: cfg.AuthTrustedProxies})
	favoriteRepository := favorites.NewRepository(pool)
	starClient, err := github.NewStarClient(cfg.GitHubAPIURL, cfg.GitHubOAuthProxy)
	if err != nil {
		return err
	}
	starService := stars.NewService(tokenRepository, oauth, starClient)
	repositoryStar := site.NewStarHandler(login, site.NewStarService(starService, siteRepository), cfg.AppBaseURL)
	favoriteSync := favorites.NewSyncService(favoriteRepository, starService, repository, projectCache)
	favoriteHandler := favorites.NewHandler(favorites.NewService(favoriteRepository, favoriteSync, repository), login, cfg.AppBaseURL)
	// Keep scheduler traffic out of the HTTP pool. Background jobs can hold a
	// session lock while waiting on GitHub; an independent pool prevents that
	// wait from consuming connections needed by request handlers.
	workerPool, err := postgres.OpenWithMaxOpenConns(ctx, cfg.DatabaseURL, 6)
	if err != nil {
		return err
	}
	defer postgres.Close(workerPool)
	var workerTokenRepository auth.TokenStore
	if cfg.GitHubOAuthClientID != "" {
		workerTokenRepository, err = auth.NewTokenRepository(workerPool, cfg.GitHubTokenEncryptionKey)
		if err != nil {
			return err
		}
	}
	workerStars := stars.NewService(workerTokenRepository, oauth, starClient)
	workerCatalog := projects.NewRepository(workerPool)
	workerCatalog.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	workerMetadata := projects.NewService(workerCatalog, client, projectCache)
	workerMetadata.Configure(cfg.ProjectBatchSize, cfg.ProjectCheckInterval)
	workerDescription := description.NewService(description.NewRepository(workerPool), descriptionGenerator, projectCache)
	workerDescription.Configure(cfg.DescriptionBatchSize)
	workerTop100 := projecttop100.NewTop100Service(projecttop100.NewRepository(workerPool, workerCatalog), client, projecttop100.NewRedisStore(redis), projectCache)
	workerSearch := search.NewService(search.NewRepository(workerPool), search.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), search.NewCache(redis), workerCatalog)
	workerDaily := projectdaily.NewDailyService(projectdaily.NewRepository(workerPool), projectdaily.NewDailyCache(redis, cfg.DailyCacheTTL, cfg.DailyNegativeCacheTTL), cfg.DailyStartDate, cfg.DailyCount)
	workerOfficial := projecttrending.NewOfficialTrendingService(projecttrending.NewRepository(workerPool, workerCatalog), client, webClient, trendingCache, projectCache, cfg.SyncInterval)
	workerReadmes := readme.NewService(readme.NewRepository(workerPool), client, workerCatalog)
	workerReadmes.Configure(cfg.ReadmeBatchSize, cfg.ReadmeCheckInterval)
	workerFavorites := favorites.NewSyncService(favorites.NewRepository(workerPool), workerStars, workerCatalog, projectCache)
	configureGitHubPause(client, workerMetadata, workerReadmes, workerOfficial, workerTop100)

	if err := pool.WithContext(ctx).Exec("SELECT 1 FROM daily_recommendations LIMIT 0").Error; err != nil {
		return fmt.Errorf("daily recommendation schema unavailable; run make db-migrate")
	}
	stopJobs := startJobs(ctx, cfg, workerMetadata, workerOfficial, workerFavorites, workerReadmes, workerTop100, workerSearch, workerDaily, workerDescription)
	defer stopJobs()
	handlers := server.Handlers{
		Projects:       projects.NewHandler(service),
		Trending:       projecttrending.NewTrendingHandler(official),
		Top100:         projecttop100.NewTop100Handler(top100),
		Daily:          projectdaily.NewDailyHandler(daily),
		Repository:     site.NewHandler(siteRepository),
		RepositoryStar: repositoryStar,
		Auth:           login,
		Favorites:      favoriteHandler,
		Readme:         readmeHandler,
		Statistics:     stats,
		Search:         search.NewHandler(searchService),
	}
	router := server.NewRouter(handlers, func(ctx context.Context) error {
		if err := postgres.Ping(ctx, pool); err != nil {
			return err
		}
		return redis.Ping(ctx).Err()
	}, httpx.PublicRateLimit(limiter, cfg.AuthTrustedProxies))
	return serve(ctx, cfg.HTTPAddr, router)
}

func configureGitHubPause(client *github.Client, metadata *projects.Service, readmes *readme.Service, trending *projecttrending.OfficialTrendingService, top100 *projecttop100.Top100Service) {
	pause := &github.Pause{}
	client.UsePause(pause)
	metadata.UsePause(pause)
	readmes.UsePause(pause)
	trending.UsePause(pause)
	top100.UsePause(pause)
}
