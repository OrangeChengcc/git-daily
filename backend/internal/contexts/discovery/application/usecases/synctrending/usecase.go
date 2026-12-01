package synctrending

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contexts/discovery/application/queries/listtrending"
	discoveryapi "gitdaily/api/internal/contexts/discovery/contracts"
	"gitdaily/api/internal/shared/github"
)

type Project = catalogapi.Project

type Store interface {
	TryTrendingSyncLock(context.Context) (func(), bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
	ReusableProject(context.Context, string) (catalogapi.Project, error)
	TrendingProject(context.Context, int64) (catalogapi.Project, error)
}

type ProjectImporter interface {
	Execute(context.Context, github.Repository) (catalogapi.ImportResult, error)
}

type GitHubClient interface {
	GetRepository(context.Context, string) (github.Repository, error)
}

type OfficialClient interface {
	GetTrending(context.Context, string) ([]discoveryapi.TrendingEntry, error)
}

type Cache interface {
	Save(context.Context, string, listtrending.TrendingResult) error
}

type ProjectCache interface{ Invalidate(context.Context) error }

type UseCase struct {
	boards       *listtrending.Handler
	pause        github.SyncPause
	repository   Store
	importer     ProjectImporter
	github       GitHubClient
	source       OfficialClient
	cache        Cache
	projectCache ProjectCache
}

func New(boards *listtrending.Handler, repository Store, importer ProjectImporter, client GitHubClient, source OfficialClient, cache Cache, projectCache ProjectCache) *UseCase {
	return &UseCase{boards: boards, pause: &github.Pause{}, repository: repository, importer: importer, github: client, source: source, cache: cache, projectCache: projectCache}
}

// Each board is published atomically, with the website order and a hard cap of fifteen.
func (u *UseCase) Sync(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	release, acquired, err := u.repository.TryTrendingSyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return nil
	}
	defer release()
	paused := u.pause.Until()
	if paused.After(time.Now()) {
		return &github.RateLimitError{RetryAt: paused}
	}
	metadataRelease, metadataAcquired, err := u.repository.TrySyncLock(ctx)
	if err != nil {
		return err
	}
	if !metadataAcquired {
		return fmt.Errorf("project metadata synchronization is in progress")
	}
	defer metadataRelease()
	refreshed := map[string]Project{}
	metadataChanged := false
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	var failures []error
	for _, period := range []string{"daily", "weekly", "monthly"} {
		entries, err := u.source.GetTrending(ctx, period)
		if err == nil {
			entries = entries[:min(15, len(entries))]
			fetchedAt := time.Now()
			board := listtrending.TrendingResult{Projects: make([]listtrending.TrendingProject, 0, len(entries)), Period: period, Page: 1, PageSize: 15, Total: len(entries), UpdatedAt: &fetchedAt}
			for _, entry := range entries {
				project, found := refreshed[entry.Repository]
				if !found {
					project, err = u.repository.ReusableProject(ctx, entry.Repository)
					if err == nil {
						found = true
						refreshed[entry.Repository] = project
					} else if !errors.Is(err, listtrending.ErrNotFound) {
						break
					}
					err = nil
				}
				if !found {
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-ticker.C:
					}
					var repo github.Repository
					if paused := u.pause.Until(); paused.After(time.Now()) {
						err = &github.RateLimitError{RetryAt: paused}
					} else {
						repo, err = u.github.GetRepository(ctx, entry.Repository)
					}
					if err != nil {
						break
					}
					imported, importErr := u.importer.Execute(ctx, repo)
					changed, err := imported.Changed, importErr
					metadataChanged = metadataChanged || changed
					if err != nil {
						break
					}
					project, err = u.repository.TrendingProject(ctx, repo.ID)
					if err != nil {
						break
					}
					refreshed[entry.Repository] = project
				}
				board.Projects = append(board.Projects, listtrending.TrendingProject{Project: project, Growth: entry.Growth, CalculatedAt: fetchedAt})
			}
			if err == nil && len(board.Projects) > 0 {
				u.boards.Publish(period, board)
				if u.cache != nil {
					if err := u.cache.Save(ctx, period, board); err != nil {
						slog.Warn("official trending cache write failed")
					}
				}
				slog.Info("official GitHub Trending refreshed", "period", period, "projects", len(board.Projects))
				continue
			}
			if err == nil {
				err = fmt.Errorf("GitHub Trending returned no projects")
			}
		}
		u.boards.MarkFailed(period)
		failures = append(failures, err)
		slog.Warn("official GitHub Trending refresh failed", "period", period, "error", err)
		var limited *github.RateLimitError
		if errors.As(err, &limited) {
			u.pause.Extend(limited.RetryAt)
			break
		}
	}
	if metadataChanged && u.projectCache != nil {
		if err := u.projectCache.Invalidate(ctx); err != nil {
			slog.Warn("project cache invalidation failed after Trending metadata import")
		}
	}
	return errors.Join(failures...)
}

func (u *UseCase) UsePause(pause github.SyncPause) {
	if pause != nil {
		u.pause = pause
	}
}
