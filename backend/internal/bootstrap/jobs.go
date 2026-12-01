package app

import (
	dailyjobs "gitdaily/api/internal/contexts/discovery/adapters/inbound/jobs/daily"
	top100jobs "gitdaily/api/internal/contexts/discovery/adapters/inbound/jobs/top100"
	trendingjobs "gitdaily/api/internal/contexts/discovery/adapters/inbound/jobs/trending"
	"gitdaily/api/internal/contexts/discovery/application/usecases/synctop100"
	"gitdaily/api/internal/contexts/discovery/application/usecases/synctrending"
	favoritesjobs "gitdaily/api/internal/contexts/favorites/adapters/inbound/jobs"

	"context"
	"gitdaily/api/internal/config"
	"gitdaily/api/internal/contexts/discovery/application/usecases/generatedaily"
	"gitdaily/api/internal/contexts/favorites/application/usecases/syncfavorites"
	"sync"
	"time"
)

// startJobs lists every background entry point and preserves the initial Trending
// barrier before project metadata synchronization. Stop joins jobs before pools close.
func startJobs(ctx context.Context, cfg config.Config, initialTrendingDone chan struct{}, official *synctrending.UseCase, favoriteSync *syncfavorites.UseCase, top100 *synctop100.UseCase, daily *generatedaily.UseCase) func() {
	workerCtx, stopWorker := context.WithCancel(ctx)
	var workers sync.WaitGroup
	start := func(run func()) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			run()
		}()
	}
	start(func() { trendingjobs.Run(workerCtx, official.Sync, cfg.SyncInterval, initialTrendingDone) })
	start(func() { favoritesjobs.Run(workerCtx, favoriteSync.SyncAll, cfg.SyncInterval) })
	start(func() { top100jobs.Run(workerCtx, top100.Sync) })
	start(func() { dailyjobs.Run(workerCtx, daily.GenerateToday, cfg.DailyStartDate, time.Now) })
	return func() {
		stopWorker()
		workers.Wait()
	}
}
