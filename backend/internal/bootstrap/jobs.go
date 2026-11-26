package app

import (
	dailyjobs "gitdaily/api/internal/contexts/discovery/daily/adapters/jobs"
	top100jobs "gitdaily/api/internal/contexts/discovery/top100/adapters/jobs"
	trendingjobs "gitdaily/api/internal/contexts/discovery/trending/adapters/jobs"
	favoritesjobs "gitdaily/api/internal/contexts/personal_library/favorites/adapters/jobs"
	taskjobs "gitdaily/api/internal/process/projecttasks/adapters/jobs"

	"context"
	"errors"
	"gitdaily/api/internal/config"
	projectsapp "gitdaily/api/internal/contexts/catalog/projects/application"
	descriptionapp "gitdaily/api/internal/contexts/content/description/application"
	readmeapp "gitdaily/api/internal/contexts/content/readme/application"
	dailyapp "gitdaily/api/internal/contexts/discovery/daily/application"
	top100app "gitdaily/api/internal/contexts/discovery/top100/application"
	trending "gitdaily/api/internal/contexts/discovery/trending/application"
	favoritesapp "gitdaily/api/internal/contexts/personal_library/favorites/application"
	searchapp "gitdaily/api/internal/contexts/search/search/application"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"sync"
	"time"
)

// startJobs lists every background entry point and preserves the initial Trending
// barrier before project metadata synchronization. Stop joins jobs before pools close.
func startJobs(ctx context.Context, cfg config.Config, service *projectsapp.Service, official *trending.OfficialTrendingService, favoriteSync *favoritesapp.SyncService, readmeService *readmeapp.Service, top100 *top100app.Top100Service, searchService *searchapp.Service, daily *dailyapp.DailyService, descriptionService *descriptionapp.Service) func() {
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
	start(func() { trendingjobs.Run(workerCtx, official.Sync, cfg.SyncInterval, initialTrendingDone) })
	start(func() { favoritesjobs.Run(workerCtx, favoriteSync.SyncAll, cfg.SyncInterval) })
	start(func() { top100jobs.Run(workerCtx, top100.Sync) })
	start(func() { dailyjobs.Run(workerCtx, daily.GenerateToday, cfg.DailyStartDate, time.Now) })
	lanes := []taskjobs.Lane{
		{Kind: projecttasksapp.Metadata, Interval: cfg.ProjectPollInterval, Timeout: 10 * time.Minute, StartAfter: initialTrendingDone, Run: func(ctx context.Context) (int, error) { return 0, service.Sync(ctx) }},
		{Kind: projecttasksapp.Readme, Interval: cfg.ReadmePollInterval, Timeout: 30 * time.Minute, Run: func(ctx context.Context) (int, error) {
			renderErr := readmeService.RenderReadmes(ctx)
			return 0, errors.Join(renderErr, readmeService.SyncReadmes(ctx))
		}},
	}
	if cfg.DescriptionAPIKey != "" {
		lanes = append(lanes, taskjobs.Lane{
			Kind: projecttasksapp.Description, Interval: cfg.DescriptionPollInterval, Timeout: 2 * time.Minute,
			Drain: true, Prepare: descriptionService.ReconcileInputs, PrepareInterval: 7 * 24 * time.Hour,
			Run: descriptionService.ProcessBatch,
		})
	}
	if cfg.EmbeddingAPIKey != "" {
		lanes = append(lanes, taskjobs.Lane{Kind: projecttasksapp.Search, Interval: time.Minute, Timeout: 5 * time.Minute, Drain: true, Prepare: searchService.Refresh, PrepareInterval: 24 * time.Hour, Run: searchService.ProcessBatch})
	}
	start(func() { taskjobs.RunScheduler(workerCtx, lanes) })
	return func() {
		stopWorker()
		workers.Wait()
	}
}
