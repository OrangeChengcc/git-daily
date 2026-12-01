// Package syncproject refreshes one catalog project from GitHub.
package syncproject

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	projecttasksapp "gitdaily/api/internal/scheduling/projecttasks/application"
	"gitdaily/api/internal/shared/github"
)

type Candidate struct {
	Claim        projecttasksapp.Claim
	ID           string
	GitHubID     int64
	Repository   string
	FailureCount int32
}

type Store interface {
	SaveClaimed(context.Context, Candidate, github.Repository, time.Time, time.Time) (bool, error)
	FailClaimed(context.Context, Candidate, time.Time, time.Time, string) (bool, error)
	Release(context.Context, []projecttasksapp.Claim) error
	TrySyncLock(context.Context) (func(), bool, error)
}

type GitHub interface {
	GetRepository(context.Context, string) (github.Repository, error)
	GetRepositoryByID(context.Context, int64) (github.Repository, error)
}

type Cache interface {
	Invalidate(context.Context) error
}

type UseCase struct {
	pause         github.SyncPause
	store         Store
	github        GitHub
	cache         Cache
	checkInterval time.Duration
	now           func() time.Time
}

func New(store Store, client GitHub, cache Cache) *UseCase {
	return &UseCase{pause: &github.Pause{}, store: store, github: client, cache: cache, checkInterval: 24 * time.Hour, now: time.Now}
}

// Execute runs one due check and shares the import lock and write safeguards
// with the manual batch command. Recorded upstream failures use the durable
// project schedule. An unrecorded failure can be retried by the caller.
func (u *UseCase) Execute(ctx context.Context, id string, claim func(context.Context, string, time.Time) ([]Candidate, error)) error {
	if u.github == nil {
		return nil
	}
	if paused := u.pause.Until(); paused.After(u.now()) {
		return &github.RateLimitError{RetryAt: paused}
	}
	release, acquired, err := u.store.TrySyncLock(ctx)
	if err != nil || !acquired {
		return err
	}
	defer release()
	rows, err := claim(ctx, id, u.now())
	if err != nil || len(rows) == 0 {
		return err
	}
	row := rows[0]
	defer u.releaseClaims(ctx, []projecttasksapp.Claim{row.Claim})
	changed, recorded, err := u.syncClaimed(ctx, row)
	u.invalidateAfterSync(ctx, changed)
	if recorded {
		slog.Warn("project metadata check failed and was rescheduled", "project", id, "error", err)
		return nil
	}
	return err
}

func (u *UseCase) Configure(checkInterval time.Duration) {
	u.checkInterval = checkInterval
}

// UsePause configures the shared pause before starting background workers.
func (u *UseCase) UsePause(pause github.SyncPause) {
	if pause != nil {
		u.pause = pause
	}
}

// UseClock sets the time source before execution.
func (u *UseCase) UseClock(now func() time.Time) {
	if now != nil {
		u.now = now
	}
}

func (u *UseCase) syncClaimed(ctx context.Context, row Candidate) (changed, failureRecorded bool, err error) {
	if paused := u.pause.Until(); paused.After(u.now()) {
		return false, false, &github.RateLimitError{RetryAt: paused}
	}
	var repo github.Repository
	if row.GitHubID > 0 {
		repo, err = u.github.GetRepositoryByID(ctx, row.GitHubID)
	} else {
		repo, err = u.github.GetRepository(ctx, row.Repository)
	}
	if ctx.Err() != nil {
		return false, false, ctx.Err()
	}
	checkedAt := u.now()
	if err == nil {
		changed, err = u.store.SaveClaimed(ctx, row, repo, checkedAt, checkedAt.Add(u.checkInterval))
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
		u.pause.Extend(resume)
		return changed, false, &github.RateLimitError{RetryAt: resume}
	}
	delay := projecttasksapp.RetryDelay(projecttasksapp.Metadata, row.FailureCount+1)
	marked, markErr := u.store.FailClaimed(ctx, row, checkedAt, checkedAt.Add(delay), err.Error())
	return changed || marked, markErr == nil, errors.Join(fmt.Errorf("sync %s: %w", row.ID, err), markErr)
}

func (u *UseCase) releaseClaims(ctx context.Context, claims []projecttasksapp.Claim) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := u.store.Release(releaseCtx, claims); err != nil {
		slog.Warn("release metadata tasks failed", "error", err)
	}
}

func (u *UseCase) invalidateAfterSync(ctx context.Context, changed bool) {
	if changed && u.cache != nil {
		cacheCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer done()
		if err := u.cache.Invalidate(cacheCtx); err != nil {
			slog.Warn("project cache invalidation failed; TTL will expire old data")
		}
	}
}
