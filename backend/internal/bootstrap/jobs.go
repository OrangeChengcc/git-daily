package app

import (
	dailyjobs "gitdaily/api/internal/contexts/daily/adapters/inbound/jobs"
	favoritesjobs "gitdaily/api/internal/contexts/favorites/adapters/inbound/jobs"
	top100jobs "gitdaily/api/internal/contexts/top100/adapters/inbound/jobs"
	trendingjobs "gitdaily/api/internal/contexts/trending/adapters/inbound/jobs"

	"context"
	"gitdaily/api/internal/config"
	dailyapp "gitdaily/api/internal/contexts/daily/application"
	favoritesapp "gitdaily/api/internal/contexts/favorites/application"
	top100app "gitdaily/api/internal/contexts/top100/application"
	trending "gitdaily/api/internal/contexts/trending/application"
	"sync"
	"time"
)

// startJobs lists every background entry point and preserves the initial Trending
// barrier before project metadata synchronization. Stop joins jobs before pools close.
func startJobs(ctx context.Context, cfg config.Config, initialTrendingDone chan struct{}, official *trending.OfficialTrendingService, favoriteSync *favoritesapp.SyncService, top100 *top100app.Top100Service, daily *dailyapp.DailyService) func() {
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
