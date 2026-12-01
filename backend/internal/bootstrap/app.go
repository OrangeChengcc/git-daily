package app

import (
	"context"
	"fmt"
	authhttp "gitdaily/api/internal/contexts/auth/adapters/inbound/http"
	authdb "gitdaily/api/internal/contexts/auth/adapters/outbound/postgres"
	authcache "gitdaily/api/internal/contexts/auth/adapters/outbound/redis"
	authclient "gitdaily/api/internal/contexts/auth/adapters/outbound/upstream"
	"gitdaily/api/internal/contexts/auth/application/beginlogin"
	"gitdaily/api/internal/contexts/auth/application/completelogin"
	"gitdaily/api/internal/contexts/auth/application/currentuser"
	"gitdaily/api/internal/contexts/auth/application/identity"
	"gitdaily/api/internal/contexts/auth/application/logout"
	projectshttp "gitdaily/api/internal/contexts/catalog/adapters/inbound/http"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	projectscache "gitdaily/api/internal/contexts/catalog/adapters/outbound/redis"
	descriptionclient "gitdaily/api/internal/contexts/catalog/adapters/outbound/upstream"
	"gitdaily/api/internal/contexts/catalog/application/generatedescriptions"
	"gitdaily/api/internal/contexts/catalog/application/importproject"
	"gitdaily/api/internal/contexts/catalog/application/listprojects"
	"gitdaily/api/internal/contexts/catalog/application/syncproject"
	dailyhttp "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/daily"
	top100http "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/top100"
	trendinghttp "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/trending"
	dailydb "gitdaily/api/internal/contexts/discovery/adapters/outbound/postgres/daily"
	top100db "gitdaily/api/internal/contexts/discovery/adapters/outbound/postgres/top100"
	trendingdb "gitdaily/api/internal/contexts/discovery/adapters/outbound/postgres/trending"
	dailycache "gitdaily/api/internal/contexts/discovery/adapters/outbound/redis/daily"
	top100cache "gitdaily/api/internal/contexts/discovery/adapters/outbound/redis/top100"
	trendingcache "gitdaily/api/internal/contexts/discovery/adapters/outbound/redis/trending"
	"gitdaily/api/internal/contexts/discovery/application/generatedaily"
	"gitdaily/api/internal/contexts/discovery/application/listtrending"
	"gitdaily/api/internal/contexts/discovery/application/synctop100"
	"gitdaily/api/internal/contexts/discovery/application/synctrending"
	favoriteshttp "gitdaily/api/internal/contexts/favorites/adapters/inbound/http"
	favoritegithub "gitdaily/api/internal/contexts/favorites/adapters/outbound/github"
	favoritesdb "gitdaily/api/internal/contexts/favorites/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/favorites/application/addfavorite"
	"gitdaily/api/internal/contexts/favorites/application/githubstars"
	"gitdaily/api/internal/contexts/favorites/application/listfavorites"
	"gitdaily/api/internal/contexts/favorites/application/removefavorite"
	"gitdaily/api/internal/contexts/favorites/application/syncfavorites"
	readmehttp "gitdaily/api/internal/contexts/readme/adapters/inbound/http"
	readmedb "gitdaily/api/internal/contexts/readme/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/readme/adapters/outbound/renderer"
	"gitdaily/api/internal/contexts/readme/application/getreadme"
	"gitdaily/api/internal/contexts/readme/application/initializereadmes"
	"gitdaily/api/internal/contexts/readme/application/renderreadmes"
	"gitdaily/api/internal/contexts/readme/application/syncreadmes"
	searchhttp "gitdaily/api/internal/contexts/search/adapters/inbound/http"
	searchdb "gitdaily/api/internal/contexts/search/adapters/outbound/postgres"
	searchcache "gitdaily/api/internal/contexts/search/adapters/outbound/redis"
	searchclient "gitdaily/api/internal/contexts/search/adapters/outbound/upstream"
	"gitdaily/api/internal/contexts/search/application/indexprojects"
	"gitdaily/api/internal/contexts/search/application/refreshindex"
	"gitdaily/api/internal/contexts/search/application/searchprojects"
	statisticshttp "gitdaily/api/internal/contexts/statistics/adapters/inbound/http"
	statisticsdb "gitdaily/api/internal/contexts/statistics/adapters/outbound/postgres"
	statisticscache "gitdaily/api/internal/contexts/statistics/adapters/outbound/redis"
	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
	"gitdaily/api/internal/contexts/statistics/application/recordvisit"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	riverjobs "gitdaily/api/internal/scheduling/projecttasks/adapters/river"
	"log/slog"
	"time"

	server "gitdaily/api/internal/adapters/inbound/http"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	"gitdaily/api/internal/config"
	"gitdaily/api/internal/platform/httpx"
	"gitdaily/api/internal/platform/postgres"
	"gitdaily/api/internal/platform/ratelimit"
	"gitdaily/api/internal/shared/github"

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
	repository := projectsdb.NewRepository(pool, projecttasksdb.NewStore)
	repository.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	client := githubapi.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken)
	projectCache := projectscache.NewCache(redis, cfg.CacheTTL)
	listQuery := listprojects.New(repository, projectCache)
	importer := importproject.New(repository)
	service := syncproject.New(repository, client, projectCache)
	service.Configure(cfg.ProjectCheckInterval)
	trendingCache := trendingcache.NewTrendingCache(redis)
	var descriptionGenerator generatedescriptions.Generator
	if cfg.DescriptionAPIKey != "" {
		descriptionGenerator = descriptionclient.NewClient(cfg.DescriptionAPIURL, cfg.DescriptionAPIKey, cfg.DescriptionModel)
	}
	descriptionService := generatedescriptions.New(repository, descriptionGenerator, projectCache)
	descriptionService.Configure(cfg.DescriptionBatchSize)
	top100Repository := top100db.NewRepository(pool, repository)
	limiter := ratelimit.New(redis)
	searchRepository := searchdb.NewRepository(pool, projecttasksdb.NewStore)
	searchEmbedder := searchclient.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel)
	searchService := searchprojects.New(searchRepository, searchEmbedder, searchcache.NewCache(redis), repository)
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

	top100 := synctop100.New(top100Repository, importer, client, top100cache.NewRedisStore(redis), projectCache)
	daily := generatedaily.New(dailydb.NewRepository(pool, repository), dailycache.NewDailyCache(redis, cfg.DailyCacheTTL, cfg.DailyNegativeCacheTTL), cfg.DailyStartDate, cfg.DailyCount)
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
	webClient, err := githubapi.NewTrendingClient("https://github.com", cfg.GitHubWebProxy)
	if err != nil {
		return err
	}
	trendingRepository := trendingdb.NewRepository(pool, repository)
	trendingQuery := listtrending.New(trendingRepository, trendingCache, cfg.SyncInterval)
	official := synctrending.New(trendingQuery, trendingRepository, importer, client, webClient, trendingCache, projectCache)
	readmeRepository := readmedb.NewRepository(pool, renderer.New(), projecttasksdb.NewStore)
	readmeSync := syncreadmes.New(readmeRepository, client)
	readmeSync.Configure(cfg.ReadmeBatchSize, cfg.ReadmeCheckInterval)
	configureGitHubPause(client, service, readmeSync, official, top100)
	readmeHandler := readmehttp.NewHandler(getreadme.New(readmeRepository, repository))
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
	statsCache := statisticscache.NewRedisCache(redis)
	statsGet := getstatistics.New(statsRepository, statsCache)
	stats := statisticshttp.NewHandler(statsGet, recordvisit.New(statsRepository, statisticscache.NewRedisDeduplicator(redis), statsGet), cfg.AppBaseURL)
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
	authStore := authcache.NewRedisStore(redis)
	var tokenRepository identity.TokenStore
	if cfg.GitHubOAuthClientID != "" {
		if len(cfg.GitHubTokenEncryptionKey) != 32 {
			return fmt.Errorf("GITHUB_TOKEN_ENCRYPTION_KEY is required when GitHub OAuth login is enabled")
		}
		tokenRepository, err = authdb.NewTokenRepository(pool, cfg.GitHubTokenEncryptionKey)
		if err != nil {
			return err
		}
	}
	login := authhttp.NewHandler(authhttp.Services{
		AllowLogin:    authStore,
		BeginLogin:    beginlogin.New(authStore, oauth),
		CompleteLogin: completelogin.New(userRepository, authStore, oauth, tokenRepository, cfg.AuthSessionTTL),
		CurrentUser:   currentuser.New(userRepository, authStore),
		Logout:        logout.New(authStore),
	},
		authhttp.Options{AppBaseURL: cfg.AppBaseURL, SessionTTL: cfg.AuthSessionTTL, Enabled: cfg.GitHubOAuthClientID != "", TrustedProxies: cfg.AuthTrustedProxies})
	starClient, err := favoritegithub.NewStarClient(cfg.GitHubAPIURL, cfg.GitHubOAuthProxy)
	if err != nil {
		return err
	}
	favoriteRepository := favoritesdb.NewRepository(pool)
	starService := githubstars.New(tokenRepository, oauth, starClient)
	favoriteSync := syncfavorites.New(favoriteRepository, starService, repository, projectCache, favoriteRepository)
	favoriteHandler := favoriteshttp.NewHandler(
		listfavorites.New(favoriteRepository, repository),
		addfavorite.New(favoriteRepository, starService, favoriteRepository),
		removefavorite.New(favoriteRepository, starService, favoriteRepository),
		favoriteSync,
		login,
		cfg.AppBaseURL,
	)
	// Keep scheduler traffic out of the HTTP pool. Background jobs can hold a
	// session lock while waiting on GitHub; an independent pool prevents that
	// wait from consuming connections needed by request handlers.
	workerPool, err := postgres.OpenWithMaxOpenConns(ctx, cfg.DatabaseURL, 6)
	if err != nil {
		return err
	}
	defer postgres.Close(workerPool)
	var workerTokenRepository identity.TokenStore
	if cfg.GitHubOAuthClientID != "" {
		workerTokenRepository, err = authdb.NewTokenRepository(workerPool, cfg.GitHubTokenEncryptionKey)
		if err != nil {
			return err
		}
	}
	workerStars := githubstars.New(workerTokenRepository, oauth, starClient)
	workerCatalog := projectsdb.NewRepository(workerPool, projecttasksdb.NewStore)
	workerCatalog.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	workerMetadata := syncproject.New(workerCatalog, client, projectCache)
	workerMetadata.Configure(cfg.ProjectCheckInterval)
	workerImporter := importproject.New(workerCatalog)
	workerDescription := generatedescriptions.New(workerCatalog, descriptionGenerator, projectCache)
	workerDescription.Configure(cfg.DescriptionBatchSize)
	workerTop100 := synctop100.New(top100db.NewRepository(workerPool, workerCatalog), workerImporter, client, top100cache.NewRedisStore(redis), projectCache)
	workerSearchRepository := searchdb.NewRepository(workerPool, projecttasksdb.NewStore)
	workerSearchEmbedder := searchclient.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel)
	workerSearchRefresh := refreshindex.New(workerSearchRepository, workerSearchEmbedder)
	workerSearchIndex := indexprojects.New(workerSearchRepository, workerSearchEmbedder)
	workerDaily := generatedaily.New(dailydb.NewRepository(workerPool, workerCatalog), dailycache.NewDailyCache(redis, cfg.DailyCacheTTL, cfg.DailyNegativeCacheTTL), cfg.DailyStartDate, cfg.DailyCount)
	workerTrendingRepository := trendingdb.NewRepository(workerPool, workerCatalog)
	workerTrendingQuery := listtrending.New(workerTrendingRepository, trendingCache, cfg.SyncInterval)
	workerOfficial := synctrending.New(workerTrendingQuery, workerTrendingRepository, workerImporter, client, webClient, trendingCache, projectCache)
	workerReadmeRepository := readmedb.NewRepository(workerPool, renderer.New(), projecttasksdb.NewStore)
	workerReadmes := syncreadmes.New(workerReadmeRepository, client)
	workerReadmes.Configure(cfg.ReadmeBatchSize, cfg.ReadmeCheckInterval)
	workerReadmeRender := renderreadmes.New(workerReadmeRepository, renderer.RenderHTML)
	workerReadmeInitialize := initializereadmes.New(workerReadmes)
	workerFavoriteRepository := favoritesdb.NewRepository(workerPool)
	workerFavorites := syncfavorites.New(workerFavoriteRepository, workerStars, workerCatalog, projectCache, workerFavoriteRepository)
	configureGitHubPause(client, workerMetadata, workerReadmes, workerOfficial, workerTop100)
	var favoriteUserIDs func(context.Context) ([]string, error)
	if cfg.GitHubOAuthClientID != "" {
		favoriteUserIDs = workerStars.UserIDs
	}

	if err := pool.WithContext(ctx).Exec("SELECT 1 FROM daily_recommendations LIMIT 0").Error; err != nil {
		return fmt.Errorf("daily recommendation schema unavailable; run make db-migrate")
	}
	workerSQL, err := workerPool.DB()
	if err != nil {
		return err
	}
	initialTrendingDone := make(chan struct{})
	projectTasks, err := riverjobs.NewProjectTaskRuntime(workerSQL, riverjobs.ProjectTaskRuntimeOptions{
		Ready:               initialTrendingDone,
		InitialTrendingDone: initialTrendingDone,
		MetadataSync: func(ctx context.Context, projectID string) error {
			return workerMetadata.Execute(ctx, projectID, workerCatalog.ClaimSyncProject)
		},
		ReadmeSync:           workerReadmes.Execute,
		ReadmeRender:         workerReadmeRender.Execute,
		ReadmeInitialize:     workerReadmeInitialize.Execute,
		DescriptionReconcile: workerCatalog.ReconcileDescriptionInputs,
		DescriptionBatch:     workerDescription.Execute,
		SearchReconcile:      workerSearchRefresh.Execute,
		SearchBatch:          workerSearchIndex.Execute,
		MetadataInterval:     cfg.ProjectPollInterval,
		ReadmeInterval:       cfg.ReadmePollInterval,
		DescriptionInterval:  cfg.DescriptionPollInterval,
		SearchInterval:       time.Minute,
		MetadataBatchSize:    cfg.ProjectBatchSize,
		DescriptionEnabled:   cfg.DescriptionAPIKey != "",
		SearchEnabled:        cfg.EmbeddingAPIKey != "",
		TrendingSync:         workerOfficial.Sync,
		TrendingInterval:     cfg.SyncInterval,
		Top100Sync:           workerTop100.Sync,
		Top100Interval:       time.Hour,
		DailyGenerate: func(ctx context.Context) (int, error) {
			result, err := workerDaily.GenerateToday(ctx)
			return result.Count, err
		},
		DailyNow:          time.Now,
		DailySchedule:     func(now time.Time) (bool, time.Time) { return dailySchedule(now, cfg.DailyStartDate) },
		FavoriteUserIDs:   favoriteUserIDs,
		FavoriteSyncUser:  workerFavorites.SyncUser,
		FavoritesInterval: cfg.SyncInterval,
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
	handlers := server.Handlers{
		Projects:   projectshttp.NewHandler(listQuery),
		Trending:   trendinghttp.NewTrendingHandler(trendingQuery),
		Top100:     top100http.NewTop100Handler(top100.Query()),
		Daily:      dailyhttp.NewDailyHandler(daily.Query()),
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

func configureGitHubPause(client *githubapi.Client, metadata *syncproject.UseCase, readmes *syncreadmes.UseCase, trending *synctrending.UseCase, top100 *synctop100.UseCase) {
	pause := &github.Pause{}
	client.UsePause(pause)
	metadata.UsePause(pause)
	readmes.UsePause(pause)
	trending.UsePause(pause)
	top100.UsePause(pause)
}
