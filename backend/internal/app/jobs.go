package app

import (
	"context"
	"sync"

	"gitdaily/api/internal/config"
	projectdaily "gitdaily/api/internal/daily"
	"gitdaily/api/internal/description"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
	projecttop100 "gitdaily/api/internal/top100"
	projecttrending "gitdaily/api/internal/trending"
)

// startJobs lists every background entry point and preserves the initial Trending
// barrier before project metadata synchronization. Stop joins jobs before pools close.
func startJobs(ctx context.Context, cfg config.Config, service *projects.Service, official *projecttrending.OfficialTrendingService, favoriteSync *favorites.SyncService, readmeService *readme.Service, top100 *projecttop100.Top100Service, searchService *search.Service, daily *projectdaily.DailyService, descriptionService *description.Service) func() {
	workerCtx, stopWorker := context.WithCancel(ctx)
	var workers sync.WaitGroup
	start := func(run func()) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			run()
		}()
	}
	initialTrendingDone := make(chan struct{})
	start(func() {
		select {
		case <-workerCtx.Done():
			return
		case <-initialTrendingDone:
		}
		service.RunScheduler(workerCtx, cfg.ProjectPollInterval)
	})
	start(func() { official.RunScheduler(workerCtx, initialTrendingDone) })
	start(func() { favoriteSync.RunScheduler(workerCtx, cfg.SyncInterval) })
	start(func() { readmeService.RunScheduler(workerCtx, cfg.ReadmePollInterval) })
	start(func() { top100.RunScheduler(workerCtx) })
	start(func() { daily.RunDailyScheduler(workerCtx) })
	if cfg.DescriptionAPIKey != "" {
		start(func() { descriptionService.RunScheduler(workerCtx, cfg.DescriptionPollInterval) })
	}
	if cfg.EmbeddingAPIKey != "" {
		start(func() { searchService.RunScheduler(workerCtx) })
	}
	return func() {
		stopWorker()
		workers.Wait()
	}
}
