package syncreadmes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	projecttasksapp "gitdaily/api/internal/scheduling/projecttasks/application"
	"gitdaily/api/internal/shared/github"
)

type Store interface {
	TryLock(context.Context, int32) (func(), bool, error)
	Candidates(context.Context, time.Time, int32, bool) ([]SyncCandidate, error)
	CompleteClaim(context.Context, SyncCandidate, string, time.Time, time.Time) error
	Release(context.Context, []projecttasksapp.Claim) error
	FailClaim(context.Context, SyncCandidate, time.Time, string) error
	SaveClaimed(context.Context, SyncCandidate, string, string, string, string, time.Time, time.Time) error
}

type GitHubReader interface {
	GetREADME(context.Context, string) (github.README, error)
}

type SyncCandidate struct {
	Claim        projecttasksapp.Claim
	ID           string
	Repository   string
	FailureCount int32
}

type UseCase struct {
	pause         github.SyncPause
	store         Store
	github        GitHubReader
	batchSize     int32
	checkInterval time.Duration
	now           func() time.Time
}

func New(store Store, githubReader GitHubReader) *UseCase {
	return &UseCase{pause: &github.Pause{}, store: store, github: githubReader, batchSize: 50, checkInterval: 7 * 24 * time.Hour, now: time.Now}
}

// WithClock sets the clock before the use case starts running.
func (u *UseCase) WithClock(now func() time.Time) *UseCase {
	u.now = now
	return u
}

func (u *UseCase) Configure(batchSize int32, checkInterval time.Duration) {
	u.batchSize, u.checkInterval = batchSize, checkInterval
}

// UsePause configures the shared pause before starting background workers.
func (u *UseCase) UsePause(pause github.SyncPause) {
	if pause != nil {
		u.pause = pause
	}
}

func (u *UseCase) Execute(ctx context.Context) error {
	_, err := u.syncBatch(ctx, false)
	return err
}

func (u *UseCase) ExecuteInitialBatch(ctx context.Context) (int, error) {
	return u.syncBatch(ctx, true)
}

func (u *UseCase) syncBatch(ctx context.Context, initialOnly bool) (int, error) {
	if u.github == nil {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	release, acquired, err := u.store.TryLock(ctx, 714203506)
	if err != nil || !acquired {
		return 0, err
	}
	defer release()
	pausedUntil := u.pause.Until()
	if !pausedUntil.IsZero() && pausedUntil.After(u.now()) {
		slog.Info("README sync paused by GitHub rate limit", "resume_at", pausedUntil)
		return 0, nil
	}
	candidates, err := u.store.Candidates(ctx, u.now(), u.batchSize, initialOnly)
	if err != nil {
		return 0, err
	}
	claims := make([]projecttasksapp.Claim, len(candidates))
	for i, c := range candidates {
		claims[i] = c.Claim
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := u.store.Release(releaseCtx, claims); err != nil {
			slog.Warn("release README tasks failed", "error", err)
		}
	}()
	var failures []error
	processed := 0
	pace := time.NewTicker(300 * time.Millisecond)
	defer pace.Stop()
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return processed, err
		}
		select {
		case <-ctx.Done():
			return processed, ctx.Err()
		case <-pace.C:
		}
		if paused := u.pause.Until(); paused.After(u.now()) {
			return processed, &github.RateLimitError{RetryAt: paused}
		}
		readme, err := u.github.GetREADME(ctx, candidate.Repository)
		if ctx.Err() != nil {
			return processed, ctx.Err()
		}
		checkedAt := u.now()
		processed++
		if errors.Is(err, github.ErrNoREADME) {
			err = u.store.CompleteClaim(ctx, candidate, "missing", checkedAt, checkedAt.Add(u.checkInterval))
			if err != nil {
				failures = append(failures, err)
			}
			continue
		}
		if err != nil {
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				resumeAt := limited.RetryAt
				if !resumeAt.After(checkedAt) {
					resumeAt = checkedAt.Add(time.Minute)
				}
				u.pause.Extend(resumeAt)
				return processed, errors.Join(append(failures, err)...)
			}
			failures = append(failures, fmt.Errorf("README fetch failed for %s: %w", candidate.ID, err))
			if markErr := u.recordFailure(ctx, candidate, checkedAt, err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		hashBytes := sha256.Sum256([]byte(readme.Content))
		hash := hex.EncodeToString(hashBytes[:])
		sourceURL := "https://github.com/" + candidate.Repository + "/blob/" + readme.CommitSHA + "/" + readme.Path
		if err := u.store.SaveClaimed(ctx, candidate, sourceURL, readme.CommitSHA, hash, readme.Content, checkedAt, checkedAt.Add(u.checkInterval)); err != nil {
			failures = append(failures, fmt.Errorf("save README for %s: %w", candidate.ID, err))
			if markErr := u.recordFailure(ctx, candidate, checkedAt, err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
		}
	}
	if processed > 0 {
		slog.Info("README sync batch finished", "checked", processed, "failures", len(failures))
	}
	return processed, errors.Join(failures...)
}

func (u *UseCase) recordFailure(ctx context.Context, candidate SyncCandidate, checkedAt time.Time, reason string) error {
	delay := projecttasksapp.RetryDelay(projecttasksapp.Readme, candidate.FailureCount+1)
	return u.store.FailClaim(ctx, candidate, checkedAt.Add(delay), reason)
}
