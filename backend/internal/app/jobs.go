package app

import (
	"context"
	"sync"

	"gitdaily/api/internal/config"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
)

// startJobs lists every background entry point and preserves the initial Trending
// barrier before project metadata synchronization. Stop joins jobs before pools close.
func startJobs(ctx context.Context, cfg config.Config, service *projects.Service, official *projects.OfficialTrendingService, favoriteSync *favorites.SyncService, readmeService *readme.Service, top100 *projects.Top100Service, searchService *search.Service) func() {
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
	if cfg.EmbeddingAPIKey != "" {
		start(func() { searchService.RunScheduler(workerCtx) })
	}
	return func() {
		stopWorker()
		workers.Wait()
	}
}
