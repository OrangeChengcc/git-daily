package top100

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gitdaily/api/internal/github"
)

// Sync checks the Redis acquisition time under a shared database lock, so
// restarts and additional instances cannot refresh a current weekly ranking.
func (s *Top100Service) Sync(ctx context.Context, force bool) (syncErr error) {
	defer func() {
		var limited *github.RateLimitError
		if errors.As(syncErr, &limited) {
			pauseCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer done()
			syncErr = errors.Join(syncErr, s.store.PauseSync(pauseCtx, limited.RetryAt))
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	release, acquired, err := s.store.TryTop100SyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("Top100 synchronization is in progress")
	}
	defer release()
	previous, err := s.boards.Load(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrInvalidBoard) {
		return err
	}
	if !force && err == nil && s.now().Sub(previous.FetchedAt) < top100Interval {
		return nil
	}
	paused, err := s.store.SyncPausedUntil(ctx)
	if err != nil {
		return err
	}
	if paused.After(s.now()) {
		return &github.RateLimitError{RetryAt: paused}
	}
	search, err := s.github.SearchRepositories(ctx, top100Query, 1)
	if err != nil {
		return err
	}
	if err := validateTop100(search); err != nil {
		return err
	}
	fetchedAt := s.now()
	githubIDs := make([]int64, 0, top100Limit)
	for _, candidate := range search.Items {
		githubIDs = append(githubIDs, candidate.ID)
	}
	existing, err := s.store.ExistingTop100Projects(ctx, githubIDs)
	if err != nil {
		return err
	}
	if len(existing) < top100Limit {
		// Only missing metadata needs the import lock; existing projects are
		// maintained by the normal project scheduler independently of rankings.
		metadataRelease, acquired, err := s.store.TrySyncLock(ctx)
		if err != nil {
			return err
		}
		if !acquired {
			return fmt.Errorf("project metadata synchronization is in progress")
		}
		defer metadataRelease()
		existing, err = s.store.ExistingTop100Projects(ctx, githubIDs)
		if err != nil {
			return err
		}
	}
	imported := false
	defer func() {
		// Even a failed collection may have refreshed some project metadata.
		if imported && s.cache != nil {
			invalidateCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer done()
			if err := s.cache.Invalidate(invalidateCtx); err != nil {
				slog.Warn("project cache invalidation failed after Top100 import")
			}
		}
	}()
	for _, candidate := range search.Items {
		if existing[candidate.ID] != "" {
			continue
		}
		timer := time.NewTimer(s.requestInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		repo, err := s.github.GetRepository(ctx, candidate.FullName)
		if err != nil {
			return err
		}
		if repo.ID != candidate.ID || repo.Visibility != "public" || repo.Disabled {
			return fmt.Errorf("Top100 candidate identity or availability changed")
		}
		if _, err := s.store.ImportRepository(ctx, repo); err != nil {
			return err
		}
		imported = true
	}
	// Resolve stable application IDs after imports, including renamed repositories.
	existing, err = s.store.ExistingTop100Projects(ctx, githubIDs)
	if err != nil {
		return err
	}
	board := Board{FetchedAt: fetchedAt, ProjectIDs: make([]string, 0, top100Limit)}
	for _, githubID := range githubIDs {
		id := existing[githubID]
		if id == "" {
			return fmt.Errorf("Top100 project metadata is incomplete")
		}
		board.ProjectIDs = append(board.ProjectIDs, id)
	}
	if err := s.boards.Save(ctx, board); err != nil {
		return err
	}

	slog.Info("GitHub global Top100 published", "projects", len(githubIDs), "fetched_at", fetchedAt)
	return nil
}

func validateTop100(result github.SearchResult) error {
	if result.Incomplete || result.TotalCount < top100Limit || len(result.Items) != top100Limit {
		return fmt.Errorf("GitHub global Top100 is incomplete")
	}
	ids := make(map[int64]bool, top100Limit)
	paths := make(map[string]bool, top100Limit)
	for index, repo := range result.Items {
		path := strings.ToLower(repo.FullName)
		if repo.ID <= 0 || repo.FullName == "" || repo.Stars == nil || *repo.Stars < 0 || ids[repo.ID] || paths[path] ||
			(index > 0 && *repo.Stars > *result.Items[index-1].Stars) {
			return fmt.Errorf("invalid GitHub global Top100 ranking")
		}
		ids[repo.ID], paths[path] = true, true
	}
	return nil
}
