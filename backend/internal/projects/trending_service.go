package projects

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gitdaily/api/internal/github"
)

type OfficialTrendingService struct {
	repository   OfficialTrendingStore
	github       GitHubClient
	source       OfficialTrendingClient
	cache        TrendingCache
	projectCache ProjectCache
	interval     time.Duration
	mutex        sync.RWMutex
	boards       map[string]TrendingResponse
	failed       map[string]bool
}

func NewOfficialTrendingService(repository OfficialTrendingStore, client GitHubClient, source OfficialTrendingClient, cache TrendingCache, projectCache ProjectCache, interval time.Duration) *OfficialTrendingService {
	return &OfficialTrendingService{repository: repository, github: client, source: source, cache: cache, projectCache: projectCache, interval: interval, boards: map[string]TrendingResponse{}, failed: map[string]bool{}}
}

func (s *OfficialTrendingService) List(ctx context.Context, period string) (TrendingResponse, error) {
	if !validPeriod(period) {
		return TrendingResponse{}, fmt.Errorf("invalid trending period")
	}
	s.mutex.RLock()
	result, found := s.boards[period]
	failed := s.failed[period]
	s.mutex.RUnlock()
	if !found && s.cache != nil {
		var err error
		result, err = s.cache.Load(ctx, period)
		if err == nil && result.Period == period && len(result.Projects) > 0 && len(result.Projects) <= 15 && result.UpdatedAt != nil {
			found = true
			s.mutex.Lock()
			if _, exists := s.boards[period]; !exists {
				s.boards[period] = result
			}
			s.mutex.Unlock()
		}
	}
	if !found {
		return TrendingResponse{Projects: []TrendingProject{}, Period: period, Page: 1, PageSize: 15, Unavailable: true}, nil
	}
	result.Unavailable = result.Unavailable || failed || time.Since(*result.UpdatedAt) > 2*s.interval
	return result, nil
}

// Each board is published atomically, with the website order and a hard cap of fifteen.
func (s *OfficialTrendingService) Sync(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	release, acquired, err := s.repository.TryTrendingSyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return nil
	}
	defer release()
	paused, err := s.repository.SyncPausedUntil(ctx)
	if err != nil {
		return err
	}
	if paused.After(time.Now()) {
		return &github.RateLimitError{RetryAt: paused}
	}
	metadataRelease, metadataAcquired, err := s.repository.TrySyncLock(ctx)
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
		entries, err := s.source.GetTrending(ctx, period)
		if err == nil {
			entries = entries[:min(15, len(entries))]
			fetchedAt := time.Now()
			board := TrendingResponse{Projects: make([]TrendingProject, 0, len(entries)), Period: period, Page: 1, PageSize: 15, Total: len(entries), UpdatedAt: &fetchedAt}
			for _, entry := range entries {
				project, found := refreshed[entry.Repository]
				if !found {
					project, err = s.repository.ReusableProject(ctx, entry.Repository)
					if err == nil {
						found = true
						refreshed[entry.Repository] = project
					} else if !errors.Is(err, ErrNotFound) {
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
					repo, err = s.github.GetRepository(ctx, entry.Repository)
					if err != nil {
						break
					}
					var changed bool
					changed, err = s.repository.ImportRepositoryIfChanged(ctx, repo)
					metadataChanged = metadataChanged || changed
					if err != nil {
						break
					}
					project, err = s.repository.TrendingProject(ctx, repo.ID)
					if err != nil {
						break
					}
					refreshed[entry.Repository] = project
				}
				board.Projects = append(board.Projects, TrendingProject{Project: project, Growth: entry.Growth, CalculatedAt: fetchedAt})
			}
			if err == nil && len(board.Projects) > 0 {
				s.mutex.Lock()
				s.boards[period] = board
				s.failed[period] = false
				s.mutex.Unlock()
				if s.cache != nil {
					if err := s.cache.Save(ctx, period, board); err != nil {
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
		s.mutex.Lock()
		s.failed[period] = true
		s.mutex.Unlock()
		failures = append(failures, err)
		slog.Warn("official GitHub Trending refresh failed", "period", period, "error", err)
		var limited *github.RateLimitError
		if errors.As(err, &limited) {
			if pauseErr := s.repository.PauseSync(ctx, limited.RetryAt); pauseErr != nil {
				failures = append(failures, pauseErr)
			}
			break
		}
	}
	if metadataChanged && s.projectCache != nil {
		if err := s.projectCache.Invalidate(ctx); err != nil {
			slog.Warn("project cache invalidation failed after Trending metadata import")
		}
	}
	return errors.Join(failures...)
}
