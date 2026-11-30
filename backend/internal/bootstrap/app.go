package app

import (
	"context"
	"fmt"
	authhttp "gitdaily/api/internal/contexts/auth/adapters/inbound/http"
	authdb "gitdaily/api/internal/contexts/auth/adapters/outbound/postgres"
	authcache "gitdaily/api/internal/contexts/auth/adapters/outbound/redis"
	authclient "gitdaily/api/internal/contexts/auth/adapters/outbound/upstream"
	authapp "gitdaily/api/internal/contexts/auth/application"
	projectshttp "gitdaily/api/internal/contexts/catalog/adapters/inbound/http"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	projectscache "gitdaily/api/internal/contexts/catalog/adapters/outbound/redis"
	"gitdaily/api/internal/contexts/catalog/application/queries/listprojects"
	"gitdaily/api/internal/contexts/catalog/application/usecases/syncproject"
	dailyhttp "gitdaily/api/internal/contexts/daily/adapters/inbound/http"
	dailydb "gitdaily/api/internal/contexts/daily/adapters/outbound/postgres"
	dailycache "gitdaily/api/internal/contexts/daily/adapters/outbound/redis"
	dailyapp "gitdaily/api/internal/contexts/daily/application"
	descriptiondb "gitdaily/api/internal/contexts/description/adapters/outbound/postgres"
	descriptionclient "gitdaily/api/internal/contexts/description/adapters/outbound/upstream"
	descriptionapp "gitdaily/api/internal/contexts/description/application"
	favoriteshttp "gitdaily/api/internal/contexts/favorites/adapters/inbound/http"
	favoritesdb "gitdaily/api/internal/contexts/favorites/adapters/outbound/postgres"
	favoritesapp "gitdaily/api/internal/contexts/favorites/application"
	readmehttp "gitdaily/api/internal/contexts/readme/adapters/inbound/http"
	readmedb "gitdaily/api/internal/contexts/readme/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/readme/adapters/outbound/renderer"
	readmeapp "gitdaily/api/internal/contexts/readme/application"
	searchhttp "gitdaily/api/internal/contexts/search/adapters/inbound/http"
	searchdb "gitdaily/api/internal/contexts/search/adapters/outbound/postgres"
	searchcache "gitdaily/api/internal/contexts/search/adapters/outbound/redis"
	searchclient "gitdaily/api/internal/contexts/search/adapters/outbound/upstream"
	searchapp "gitdaily/api/internal/contexts/search/application"
	starsapp "gitdaily/api/internal/contexts/stars/application"
	statisticshttp "gitdaily/api/internal/contexts/statistics/adapters/inbound/http"
	statisticsdb "gitdaily/api/internal/contexts/statistics/adapters/outbound/postgres"
	statisticscache "gitdaily/api/internal/contexts/statistics/adapters/outbound/redis"
	statisticsapp "gitdaily/api/internal/contexts/statistics/application"
	top100http "gitdaily/api/internal/contexts/top100/adapters/inbound/http"
	top100db "gitdaily/api/internal/contexts/top100/adapters/outbound/postgres"
	top100cache "gitdaily/api/internal/contexts/top100/adapters/outbound/redis"
	top100app "gitdaily/api/internal/contexts/top100/application"
	trendinghttp "gitdaily/api/internal/contexts/trending/adapters/inbound/http"
	trendingdb "gitdaily/api/internal/contexts/trending/adapters/outbound/postgres"
	trendingcache "gitdaily/api/internal/contexts/trending/adapters/outbound/redis"
	trendingapp "gitdaily/api/internal/contexts/trending/application"
	riverjobs "gitdaily/api/internal/process/projecttasks/adapters/river"
	"log/slog"
	"time"

	server "gitdaily/api/internal/adapters/inbound/http"
	"gitdaily/api/internal/adapters/outbound/github"
	"gitdaily/api/internal/config"
	"gitdaily/api/internal/platform/httpx"
	"gitdaily/api/internal/platform/postgres"
	"gitdaily/api/internal/platform/ratelimit"

	redisplatform "gitdaily/api/internal/platform/redis"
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
	err = pool.WithContext(schemaCtx).Exec("SELECT 1 FROM projects p LEFT JOIN user_favorites f ON f.project_id = p.id LEFT JOIN project_readmes r ON r.project_id = p.id LEFT JOIN project_search_documents sd ON sd.project_id = p.id LEFT JOIN project_tasks t ON t.project_id = p.id LIMIT 0").Error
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
	if err := pool.WithContext(ctx).Raw("SELECT count(*) FROM pg_trigger WHERE NOT tgisinternal AND ((tgrelid=to_regclass('projects') AND tgname='projects_visibility_boundary') OR (tgrelid IN (to_regclass('project_readmes'),to_regclass('project_readme_renders'),to_regclass('project_search_documents')) AND tgname IN ('public_readmes','public_renders','public_search')))").Scan(&visibilityTriggers).Error; err != nil || visibilityTriggers != 4 {
		return fmt.Errorf("public visibility boundary unavailable; run make db-migrate")
	}
	redis := redisplatform.NewClient(cfg.RedisAddr, cfg.RedisPassword)
	defer redis.Close()
	pingCtx, pingCancel := context.WithTimeout(ctx, time.Second)
	if err := redis.Ping(pingCtx).Err(); err != nil {
		slog.Warn("Redis unavailable; HTTP quotas and writes will fail closed")
	}
	pingCancel()
	repository := projectsdb.NewRepository(pool)
	repository.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	client := github.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken)
	projectCache := projectscache.NewCache(redis, cfg.CacheTTL)
	listQuery := listprojects.New(repository, projectCache)
	service := syncproject.New(repository, client, projectCache)
	service.Configure(cfg.ProjectCheckInterval)
	trendingCache := trendingcache.NewTrendingCache(redis)
	var descriptionGenerator descriptionapp.DescriptionGenerator
	if cfg.DescriptionAPIKey != "" {
		descriptionGenerator = descriptionclient.NewClient(cfg.DescriptionAPIURL, cfg.DescriptionAPIKey, cfg.DescriptionModel)
	}
	descriptionService := descriptionapp.NewService(descriptiondb.NewRepository(pool), descriptionGenerator, projectCache)
	descriptionService.Configure(cfg.DescriptionBatchSize)
	top100Repository := top100db.NewRepository(pool, repository)
	limiter := ratelimit.New(redis)
	searchService := searchapp.NewService(searchdb.NewRepository(pool), searchclient.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), searchcache.NewCache(redis), repository)
	searchService.UseEmbeddingBudget(limiter)
	if mode.IndexSearch {
		if cfg.EmbeddingAPIKey == "" {
			return fmt.Errorf("EMBEDDING_API_KEY is required for search indexing")
		}
		sqlDB, err := pool.DB()
		if err != nil {
			return err
		}
		return riverjobs.EnqueueTrigger(ctx, sqlDB, riverjobs.TriggerSearch)
	}

	top100 := top100app.NewTop100Service(top100Repository, client, top100cache.NewRedisStore(redis), projectCache)
	daily := dailyapp.NewDailyService(dailydb.NewRepository(pool, repository), dailycache.NewDailyCache(redis, cfg.DailyCacheTTL, cfg.DailyNegativeCacheTTL), cfg.DailyStartDate, cfg.DailyCount)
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
		sqlDB, err := pool.DB()
		if err != nil {
			return err
		}
		return riverjobs.EnqueueTrigger(ctx, sqlDB, riverjobs.TriggerDescription)
	}
	webClient, err := github.NewTrendingClient("https://github.com", cfg.GitHubWebProxy)
	if err != nil {
		return err
	}
	trendingRepository := trendingdb.NewRepository(pool, repository)
	official := trendingapp.NewOfficialTrendingService(trendingRepository, client, webClient, trendingCache, projectCache, cfg.SyncInterval)
	readmeRepository := readmedb.NewRepository(pool, renderer.New())
	readmeService := readmeapp.NewService(readmeRepository, client, repository, renderer.RenderHTML)
	readmeService.Configure(cfg.ReadmeBatchSize, cfg.ReadmeCheckInterval)
	configureGitHubPause(client, service, readmeService, official, top100)
	readmeHandler := readmehttp.NewHandler(readmeService)
	if mode.RenderReadmes {
		sqlDB, err := pool.DB()
		if err != nil {
			return err
		}
		return riverjobs.EnqueueTrigger(ctx, sqlDB, riverjobs.TriggerReadmeRender)
	}
	if mode.SyncReadmes {
		sqlDB, err := pool.DB()
		if err != nil {
			return err
		}
		return riverjobs.EnqueueTrigger(ctx, sqlDB, riverjobs.TriggerReadmeSync)
	}
	if mode.InitializeReadmes {
		sqlDB, err := pool.DB()
		if err != nil {
			return err
		}
		return riverjobs.EnqueueTrigger(ctx, sqlDB, riverjobs.TriggerReadmeInitialize)
	}
	if mode.SyncProjects {
		sqlDB, err := pool.DB()
		if err != nil {
			return err
		}
		return riverjobs.EnqueueTrigger(ctx, sqlDB, riverjobs.TriggerMetadata)
	}
	if mode.SyncTrending {
		return official.Sync(ctx)
	}
	if mode.SyncTop100 {
		return top100.Sync(ctx, true)
	}
	userRepository := authdb.NewRepository(pool)
	statsRepository := statisticsdb.NewRepository(pool)
	checkStatsCtx, checkStatsCancel := context.WithTimeout(ctx, 5*time.Second)
	// Validate PostgreSQL directly: a cached snapshot must not hide a missing migration.
	err = pool.WithContext(checkStatsCtx).Exec("SELECT statistic_date, new_visits, new_registrations FROM site_daily_statistics LIMIT 0").Error
	checkStatsCancel()
	if err != nil {
		return fmt.Errorf("site statistics schema unavailable; run make db-migrate")
	}
	stats := statisticshttp.NewHandler(statisticsapp.NewService(statsRepository, statisticscache.NewRedisDeduplicator(redis), statisticscache.NewRedisCache(redis)), cfg.AppBaseURL)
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
	oauth, err := authclient.NewGitHubOAuth(cfg.GitHubOAuthClientID, cfg.GitHubOAuthClientSecret, cfg.GitHubOAuthCallbackURL, cfg.GitHubOAuthProxy)
	if err != nil {
		return err
	}
	var tokenRepository authapp.TokenStore
	if cfg.GitHubOAuthClientID != "" {
		if len(cfg.GitHubTokenEncryptionKey) != 32 {
			return fmt.Errorf("GITHUB_TOKEN_ENCRYPTION_KEY is required when GitHub OAuth login is enabled")
		}
		tokenRepository, err = authdb.NewTokenRepository(pool, cfg.GitHubTokenEncryptionKey)
		if err != nil {
			return err
		}
	}
	loginService := authapp.NewService(userRepository, authcache.NewRedisStore(redis), oauth, tokenRepository, cfg.AuthSessionTTL)
	login := authhttp.NewHandler(loginService,
		authhttp.Options{AppBaseURL: cfg.AppBaseURL, SessionTTL: cfg.AuthSessionTTL, Enabled: cfg.GitHubOAuthClientID != "", TrustedProxies: cfg.AuthTrustedProxies})
	favoriteRepository := favoritesdb.NewRepository(pool)
	starClient, err := github.NewStarClient(cfg.GitHubAPIURL, cfg.GitHubOAuthProxy)
	if err != nil {
		return err
	}
	starService := starsapp.NewService(tokenRepository, oauth, starClient)
	favoriteSync := favoritesapp.NewSyncService(favoriteRepository, starService, repository, projectCache)
	favoriteHandler := favoriteshttp.NewHandler(favoritesapp.NewService(favoriteRepository, favoriteSync, repository), login, cfg.AppBaseURL)
	// Keep scheduler traffic out of the HTTP pool. Background jobs can hold a
	// session lock while waiting on GitHub; an independent pool prevents that
	// wait from consuming connections needed by request handlers.
	workerPool, err := postgres.OpenWithMaxOpenConns(ctx, cfg.DatabaseURL, 6)
	if err != nil {
		return err
	}
	defer postgres.Close(workerPool)
	var workerTokenRepository authapp.TokenStore
	if cfg.GitHubOAuthClientID != "" {
		workerTokenRepository, err = authdb.NewTokenRepository(workerPool, cfg.GitHubTokenEncryptionKey)
		if err != nil {
			return err
		}
	}
	workerStars := starsapp.NewService(workerTokenRepository, oauth, starClient)
	workerCatalog := projectsdb.NewRepository(workerPool)
	workerCatalog.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	workerMetadata := syncproject.New(workerCatalog, client, projectCache)
	workerMetadata.Configure(cfg.ProjectCheckInterval)
	workerDescription := descriptionapp.NewService(descriptiondb.NewRepository(workerPool), descriptionGenerator, projectCache)
	workerDescription.Configure(cfg.DescriptionBatchSize)
	workerTop100 := top100app.NewTop100Service(top100db.NewRepository(workerPool, workerCatalog), client, top100cache.NewRedisStore(redis), projectCache)
	workerSearch := searchapp.NewService(searchdb.NewRepository(workerPool), searchclient.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), searchcache.NewCache(redis), workerCatalog)
	workerDaily := dailyapp.NewDailyService(dailydb.NewRepository(workerPool, workerCatalog), dailycache.NewDailyCache(redis, cfg.DailyCacheTTL, cfg.DailyNegativeCacheTTL), cfg.DailyStartDate, cfg.DailyCount)
	workerOfficial := trendingapp.NewOfficialTrendingService(trendingdb.NewRepository(workerPool, workerCatalog), client, webClient, trendingCache, projectCache, cfg.SyncInterval)
	workerReadmes := readmeapp.NewService(readmedb.NewRepository(workerPool, renderer.New()), client, workerCatalog, renderer.RenderHTML)
	workerReadmes.Configure(cfg.ReadmeBatchSize, cfg.ReadmeCheckInterval)
	workerFavorites := favoritesapp.NewSyncService(favoritesdb.NewRepository(workerPool), workerStars, workerCatalog, projectCache)
	configureGitHubPause(client, workerMetadata, workerReadmes, workerOfficial, workerTop100)

	if err := pool.WithContext(ctx).Exec("SELECT 1 FROM daily_recommendations LIMIT 0").Error; err != nil {
		return fmt.Errorf("daily recommendation schema unavailable; run make db-migrate")
	}
	workerSQL, err := workerPool.DB()
	if err != nil {
		return err
	}
	initialTrendingDone := make(chan struct{})
	projectTasks, err := riverjobs.NewProjectTaskRuntime(workerSQL, riverjobs.ProjectTaskRuntimeOptions{
		Ready: initialTrendingDone,
		MetadataSync: func(ctx context.Context, projectID string) error {
			return workerMetadata.Execute(ctx, projectID, workerCatalog.ClaimSyncProject)
		},
		ReadmeSync:           workerReadmes.SyncReadmes,
		ReadmeRender:         workerReadmes.RenderReadmes,
		ReadmeInitialize:     workerReadmes.InitializeReadmes,
		DescriptionReconcile: workerDescription.ReconcileInputs,
		DescriptionBatch:     workerDescription.ProcessBatch,
		SearchReconcile:      workerSearch.Refresh,
		SearchBatch:          workerSearch.ProcessBatch,
		MetadataInterval:     cfg.ProjectPollInterval,
		ReadmeInterval:       cfg.ReadmePollInterval,
		DescriptionInterval:  cfg.DescriptionPollInterval,
		SearchInterval:       time.Minute,
		MetadataBatchSize:    cfg.ProjectBatchSize,
		DescriptionEnabled:   cfg.DescriptionAPIKey != "",
		SearchEnabled:        cfg.EmbeddingAPIKey != "",
	})
	if err != nil {
		return fmt.Errorf("configure River project task runtime: %w", err)
	}
	if err := projectTasks.Start(ctx); err != nil {
		return fmt.Errorf("start River project task runtime: %w", err)
	}
	defer func() {
		if err := projectTasks.Stop(context.Background()); err != nil {
			slog.Warn("stop River project task runtime failed", "error", err)
		}
	}()
	stopJobs := startJobs(ctx, cfg, initialTrendingDone, workerOfficial, workerFavorites, workerTop100, workerDaily)
	defer stopJobs()
	handlers := server.Handlers{
		Projects:   projectshttp.NewHandler(listQuery),
		Trending:   trendinghttp.NewTrendingHandler(official),
		Top100:     top100http.NewTop100Handler(top100),
		Daily:      dailyhttp.NewDailyHandler(daily),
		Auth:       login,
		Favorites:  favoriteHandler,
		Readme:     readmeHandler,
		Statistics: stats,
		Search:     searchhttp.NewHandler(searchService),
	}
	router := server.NewRouter(handlers, func(ctx context.Context) error {
		if err := postgres.Ping(ctx, pool); err != nil {
			return err
		}
		return redis.Ping(ctx).Err()
	}, httpx.PublicRateLimit(limiter, cfg.AuthTrustedProxies))
	return serve(ctx, cfg.HTTPAddr, router)
}

func configureGitHubPause(client *github.Client, metadata *syncproject.UseCase, readmes *readmeapp.Service, trending *trendingapp.OfficialTrendingService, top100 *top100app.Top100Service) {
	pause := &github.Pause{}
	client.UsePause(pause)
	metadata.UsePause(pause)
	readmes.UsePause(pause)
	trending.UsePause(pause)
	top100.UsePause(pause)
}
