package application

import (
	"context"
	"errors"
	"fmt"
	"gitdaily/api/internal/contracts/github"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"log/slog"
	"time"
)

// Sync checks only a bounded due batch. Reads continue using saved metadata.
func (s *Service) Sync(ctx context.Context) error {
	if s.github == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	release, acquired, err := s.store.TrySyncLock(ctx)
	if err != nil || !acquired {
		return err
	}
	defer release()
	paused := s.pause.Until()
	if paused.After(s.now()) {
		return nil
	}
	rows, err := s.store.ListSyncCandidates(ctx, s.now(), s.batchSize)
	if err != nil {
		return err
	}
	claims := make([]projecttasksapp.Claim, len(rows))
	for i, row := range rows {
		claims[i] = row.Claim
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.store.Release(releaseCtx, claims); err != nil {
			slog.Warn("release metadata tasks failed", "error", err)
		}
	}()
	dirty := false
	defer func() {
		if dirty && s.cache != nil {
			cacheCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer done()
			if err := s.cache.Invalidate(cacheCtx); err != nil {
				slog.Warn("project cache invalidation failed; TTL will expire old data")
			}
		}
	}()
	var failures []error
	for index, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if index > 0 && s.requestInterval > 0 {
			timer := time.NewTimer(s.requestInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if paused := s.pause.Until(); paused.After(s.now()) {
			return &github.RateLimitError{RetryAt: paused}
		}
		var repo github.Repository
		if row.GitHubID > 0 {
			repo, err = s.github.GetRepositoryByID(ctx, row.GitHubID)
		} else {
			repo, err = s.github.GetRepository(ctx, row.Repository)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		checkedAt := s.now()
		if err == nil {
			var changed bool
			changed, err = s.store.SaveClaimed(ctx, row, repo, checkedAt, checkedAt.Add(s.checkInterval))
			dirty = dirty || changed
		}
		if err != nil {
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				resume := limited.RetryAt
				if !resume.After(checkedAt) {
					resume = checkedAt.Add(time.Minute)
				}
				s.pause.Extend(resume)
				return errors.Join(append(failures, err)...)
			}
			failures = append(failures, fmt.Errorf("sync %s: %w", row.ID, err))
			delay := projecttasksapp.RetryDelay(projecttasksapp.Metadata, row.FailureCount+1)
			changed, markErr := s.store.FailClaimed(ctx, row, checkedAt, checkedAt.Add(delay), err.Error())
			dirty = dirty || changed
			if markErr != nil {
				failures = append(failures, markErr)
			}
		}
	}
	if len(rows) > 0 {
		slog.Info("GitHub metadata sync batch finished", "projects", len(rows), "failures", len(failures))
	}
	return errors.Join(failures...)
}
