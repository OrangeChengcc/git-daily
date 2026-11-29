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
	defer s.releaseClaims(ctx, claims)
	dirty := false
	defer func() { s.invalidateAfterSync(ctx, dirty) }()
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
		changed, _, err := s.syncClaimed(ctx, row)
		dirty = dirty || changed
		if err != nil {
			failures = append(failures, err)
			var limited *github.RateLimitError
			if ctx.Err() != nil || errors.As(err, &limited) {
				return errors.Join(failures...)
			}
		}
	}
	if len(rows) > 0 {
		slog.Info("GitHub metadata sync batch finished", "projects", len(rows), "failures", len(failures))
	}
	return errors.Join(failures...)
}

// SyncProject runs one due check and shares the import lock and write safeguards
// with the manual batch command. Recorded upstream failures use the durable
// project schedule. An unrecorded failure can be retried by the caller.
func (s *Service) SyncProject(ctx context.Context, id string, claim func(context.Context, string, time.Time) ([]SyncCandidate, error)) error {
	if s.github == nil {
		return nil
	}
	if paused := s.pause.Until(); paused.After(s.now()) {
		return &github.RateLimitError{RetryAt: paused}
	}
	release, acquired, err := s.store.TrySyncLock(ctx)
	if err != nil || !acquired {
		return err
	}
	defer release()
	rows, err := claim(ctx, id, s.now())
	if err != nil || len(rows) == 0 {
		return err
	}
	row := rows[0]
	defer s.releaseClaims(ctx, []projecttasksapp.Claim{row.Claim})
	changed, recorded, err := s.syncClaimed(ctx, row)
	s.invalidateAfterSync(ctx, changed)
	if recorded {
		slog.Warn("project metadata check failed and was rescheduled", "project", id, "error", err)
		return nil
	}
	return err
}

func (s *Service) syncClaimed(ctx context.Context, row SyncCandidate) (changed, failureRecorded bool, err error) {
	if paused := s.pause.Until(); paused.After(s.now()) {
		return false, false, &github.RateLimitError{RetryAt: paused}
	}
	var repo github.Repository
	if row.GitHubID > 0 {
		repo, err = s.github.GetRepositoryByID(ctx, row.GitHubID)
	} else {
		repo, err = s.github.GetRepository(ctx, row.Repository)
	}
	if ctx.Err() != nil {
		return false, false, ctx.Err()
	}
	checkedAt := s.now()
	if err == nil {
		changed, err = s.store.SaveClaimed(ctx, row, repo, checkedAt, checkedAt.Add(s.checkInterval))
		if err == nil {
			return changed, false, nil
		}
	}
	var limited *github.RateLimitError
	if errors.As(err, &limited) {
		resume := limited.RetryAt
		if !resume.After(checkedAt) {
			resume = checkedAt.Add(time.Minute)
		}
		s.pause.Extend(resume)
		return changed, false, &github.RateLimitError{RetryAt: resume}
	}
	delay := projecttasksapp.RetryDelay(projecttasksapp.Metadata, row.FailureCount+1)
	marked, markErr := s.store.FailClaimed(ctx, row, checkedAt, checkedAt.Add(delay), err.Error())
	return changed || marked, markErr == nil, errors.Join(fmt.Errorf("sync %s: %w", row.ID, err), markErr)
}

func (s *Service) releaseClaims(ctx context.Context, claims []projecttasksapp.Claim) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.store.Release(releaseCtx, claims); err != nil {
		slog.Warn("release metadata tasks failed", "error", err)
	}
}

func (s *Service) invalidateAfterSync(ctx context.Context, changed bool) {
	if changed && s.cache != nil {
		cacheCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer done()
		if err := s.cache.Invalidate(cacheCtx); err != nil {
			slog.Warn("project cache invalidation failed; TTL will expire old data")
		}
	}
}
