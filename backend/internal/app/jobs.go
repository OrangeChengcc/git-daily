package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"gitdaily/api/internal/config"
	projectdaily "gitdaily/api/internal/daily"
	"gitdaily/api/internal/description"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/projecttasks"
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
	start(func() { official.RunScheduler(workerCtx, initialTrendingDone) })
	start(func() { favoriteSync.RunScheduler(workerCtx, cfg.SyncInterval) })
	start(func() { top100.RunScheduler(workerCtx) })
	start(func() { daily.RunDailyScheduler(workerCtx) })
	lanes := []projecttasks.Lane{
		{Kind: projecttasks.Metadata, Interval: cfg.ProjectPollInterval, Timeout: 10 * time.Minute, StartAfter: initialTrendingDone, Run: func(ctx context.Context) (int, error) { return 0, service.Sync(ctx) }},
		{Kind: projecttasks.Readme, Interval: cfg.ReadmePollInterval, Timeout: 30 * time.Minute, Run: func(ctx context.Context) (int, error) {
			renderErr := readmeService.RenderReadmes(ctx)
			return 0, errors.Join(renderErr, readmeService.SyncReadmes(ctx))
		}},
	}
	if cfg.DescriptionAPIKey != "" {
		lanes = append(lanes, projecttasks.Lane{
			Kind: projecttasks.Description, Interval: cfg.DescriptionPollInterval, Timeout: 2 * time.Minute,
			Drain: true, Prepare: descriptionService.ReconcileInputs, PrepareInterval: 7 * 24 * time.Hour,
			Run: descriptionService.ProcessBatch,
		})
	}
	if cfg.EmbeddingAPIKey != "" {
		lanes = append(lanes, projecttasks.Lane{Kind: projecttasks.Search, Interval: time.Minute, Timeout: 5 * time.Minute, Drain: true, Prepare: searchService.Refresh, PrepareInterval: 24 * time.Hour, Run: searchService.ProcessBatch})
	}
	start(func() { projecttasks.RunScheduler(workerCtx, lanes) })
	return func() {
		stopWorker()
		workers.Wait()
	}
}
