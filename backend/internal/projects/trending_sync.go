package projects

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

func (s *TrendingService) Sync(ctx context.Context) error {
	return s.sync(ctx, s.now())
}

func (s *TrendingService) sync(ctx context.Context, dueBefore time.Time) error {
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	release, acquired, err := s.store.TryStarSyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		slog.Info("star sync skipped: another instance holds the lock")
		return nil
	}
	defer release()
	rows, err := s.store.ListStarSyncCandidates(ctx, dueBefore)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}

	// Three workers share one request clock; metadata refresh uses its own lock.
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	jobs := make(chan db.ProjectCatalog)
	var workers sync.WaitGroup
	var mutex sync.Mutex
	var failures []error
	succeeded := 0
	recordError := func(err error) {
		mutex.Lock()
		failures = append(failures, err)
		mutex.Unlock()
	}
	for range 3 {
		workers.Go(func() {
			for row := range jobs {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
				path := row.ID
				if row.GithubFullName.Valid && row.GithubFullName.String != "" {
					path = row.GithubFullName.String
				}
				history, fetchErr := s.github.GetStarHistory(ctx, path)
				fetchedAt := s.now()
				var totals StarTotals
				if fetchErr == nil {
					totals, fetchErr = calculateStarTotals(history, row.GithubCreatedAt.Time, fetchedAt)
				}
				if fetchErr == nil {
					fetchErr = s.store.SaveStarHistory(ctx, row.ID, history, totals, fetchedAt)
				}
				if fetchErr != nil {
					var limited *github.RateLimitError
					if errors.As(fetchErr, &limited) {
						recordError(limited)
						cancel()
						return
					}
					if ctx.Err() != nil {
						return
					}
					slog.Warn("star history sync failed", "project", row.ID, "error", fetchErr)
					recordError(fmt.Errorf("star sync failed for %s: %w", row.ID, fetchErr))
					if err := s.store.MarkStarSyncFailed(ctx, row.ID); err != nil {
						recordError(err)
					}
					continue
				}
				mutex.Lock()
				succeeded++
				if succeeded%100 == 0 {
					slog.Info("star history sync progress", "synced", succeeded, "total", len(rows))
				}
				mutex.Unlock()
			}
		})
	}
send:
	for _, row := range rows {
		select {
		case <-ctx.Done():
			break send
		case jobs <- row:
		}
	}
	close(jobs)
	workers.Wait()
	slog.Info("star history sync finished", "synced", succeeded, "total", len(rows), "failures", len(failures))
	if parent.Err() != nil {
		return parent.Err()
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	return ctx.Err()
}
