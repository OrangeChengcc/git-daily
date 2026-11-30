package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"gitdaily/api/internal/contracts/github"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"log/slog"
	"time"
)

// RenderReadmes backfills existing snapshots and rebuilds outdated renderer
// versions without GitHub calls.
func (s *Service) RenderReadmes(ctx context.Context) error {
	// Rendering and daily publication use separate advisory lock IDs.
	release, acquired, err := s.store.TryLock(ctx, 714203505)
	if err != nil || !acquired {
		return err
	}
	defer release()
	candidates, err := s.store.RenderCandidates(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		rendered, err := s.renderHTML(candidate.Content, candidate.SourceURL)
		if err == nil {
			err = s.store.SaveRender(ctx, candidate, rendered)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("render README for %s: %w", candidate.ProjectID, err))
		}
	}
	if len(candidates) > 0 {
		slog.Info("README HTML rendering finished", "projects", len(candidates), "failures", len(failures))
	}
	return errors.Join(failures...)
}

func (s *Service) SyncReadmes(ctx context.Context) error {
	_, err := s.syncBatch(ctx, false)
	return err
}

// InitializeReadmes drains only never-attempted projects. Retries and normal
// seven-day rotation stay with the hourly worker; an error stops initialization.
func (s *Service) InitializeReadmes(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	for {
		processed, err := s.syncBatch(ctx, true)
		if err != nil || processed == 0 {
			return err
		}
	}
}

func (s *Service) syncBatch(ctx context.Context, initialOnly bool) (int, error) {
	if s.github == nil {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	release, acquired, err := s.store.TryLock(ctx, 714203506)
	if err != nil || !acquired {
		return 0, err
	}
	defer release()
	pausedUntil := s.pause.Until()
	if !pausedUntil.IsZero() && pausedUntil.After(s.now()) {
		slog.Info("README sync paused by GitHub rate limit", "resume_at", pausedUntil)
		return 0, nil
	}
	candidates, err := s.store.Candidates(ctx, s.now(), s.batchSize, initialOnly)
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
		if err := s.store.Release(releaseCtx, claims); err != nil {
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
		if paused := s.pause.Until(); paused.After(s.now()) {
			return processed, &github.RateLimitError{RetryAt: paused}
		}
		readme, err := s.github.GetREADME(ctx, candidate.Repository)
		if ctx.Err() != nil {
			return processed, ctx.Err()
		}
		checkedAt := s.now()
		processed++
		if errors.Is(err, github.ErrNoREADME) {
			err = s.store.CompleteClaim(ctx, candidate, "missing", checkedAt, checkedAt.Add(s.checkInterval))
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
				s.pause.Extend(resumeAt)
				return processed, errors.Join(append(failures, err)...)
			}
			failures = append(failures, fmt.Errorf("README fetch failed for %s: %w", candidate.ID, err))
			if markErr := s.recordFailure(ctx, candidate, checkedAt, err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		hashBytes := sha256.Sum256([]byte(readme.Content))
		hash := hex.EncodeToString(hashBytes[:])
		sourceURL := "https://github.com/" + candidate.Repository + "/blob/" + readme.CommitSHA + "/" + readme.Path
		if err := s.store.SaveClaimed(ctx, candidate, sourceURL, readme.CommitSHA, hash, readme.Content, checkedAt, checkedAt.Add(s.checkInterval)); err != nil {
			failures = append(failures, fmt.Errorf("save README for %s: %w", candidate.ID, err))
			if markErr := s.recordFailure(ctx, candidate, checkedAt, err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
		}
	}
	if processed > 0 {
		slog.Info("README sync batch finished", "checked", processed, "failures", len(failures))
	}
	return processed, errors.Join(failures...)
}

func (s *Service) recordFailure(ctx context.Context, candidate SyncCandidate, checkedAt time.Time, reason string) error {
	delay := projecttasksapp.RetryDelay(projecttasksapp.Readme, candidate.FailureCount+1)
	return s.store.FailClaim(ctx, candidate, checkedAt.Add(delay), reason)
}
