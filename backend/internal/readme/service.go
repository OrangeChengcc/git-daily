package readme

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

type GitHubReader interface {
	GetREADME(context.Context, string) (github.README, error)
}

type Service struct {
	store         *Repository
	github        GitHubReader
	batchSize     int32
	checkInterval time.Duration
	now           func() time.Time
}

func NewService(store *Repository, githubReader GitHubReader) *Service {
	return &Service{store: store, github: githubReader, batchSize: 50, checkInterval: 7 * 24 * time.Hour, now: time.Now}
}

func (s *Service) Configure(batchSize int32, checkInterval time.Duration) {
	s.batchSize, s.checkInterval = batchSize, checkInterval
}

func (s *Service) RunScheduler(ctx context.Context, interval time.Duration) {
	s.run(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.run(ctx)
		}
	}
}

func (s *Service) run(ctx context.Context) {
	if err := s.RenderReadmes(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("README HTML rendering incomplete", "error", err)
	}
	if err := s.SyncReadmes(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("README sync incomplete", "error", err)
	}
}

// RenderReadmes backfills existing snapshots and rebuilds outdated renderer
// versions without GitHub calls.
func (s *Service) RenderReadmes(ctx context.Context) error {
	release, acquired, err := s.store.tryLock(ctx, 714203505)
	if err != nil || !acquired {
		return err
	}
	defer release()
	candidates, err := s.store.queries.ListReadmeRenderCandidates(ctx, rendererVersion)
	if err != nil {
		return err
	}
	var failures []error
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		rendered, err := RenderHTML(candidate.Content, candidate.SourceUrl)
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
	release, acquired, err := s.store.tryLock(ctx, 714203504)
	if err != nil || !acquired {
		return 0, err
	}
	defer release()
	pausedUntil, err := s.store.queries.GetReadmeSyncPause(ctx)
	if err != nil {
		return 0, err
	}
	if pausedUntil.Valid && pausedUntil.Time.After(s.now()) {
		slog.Info("README sync paused by GitHub rate limit", "resume_at", pausedUntil.Time)
		return 0, nil
	}
	candidates, err := s.store.queries.ListReadmeCandidates(ctx, db.ListReadmeCandidatesParams{
		DueAt: dateTime(s.now()), BatchSize: s.batchSize, InitialOnly: initialOnly,
	})
	if err != nil {
		return 0, err
	}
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
		readme, err := s.github.GetREADME(ctx, candidate.Repository)
		if ctx.Err() != nil {
			return processed, ctx.Err()
		}
		checkedAt := s.now()
		processed++
		if errors.Is(err, github.ErrNoREADME) {
			err = s.store.queries.CompleteReadmeCheck(ctx, db.CompleteReadmeCheckParams{
				ProjectID: candidate.ID, Status: "missing", CheckedAt: dateTime(checkedAt), NextCheckAt: dateTime(checkedAt.Add(s.checkInterval)),
			})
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
				pauseErr := s.store.queries.PauseReadmeSync(ctx, dateTime(resumeAt))
				return processed, errors.Join(append(failures, err, pauseErr)...)
			}
			failures = append(failures, fmt.Errorf("README fetch failed for %s: %w", candidate.ID, err))
			if markErr := s.recordFailure(ctx, candidate, checkedAt); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		hashBytes := sha256.Sum256([]byte(readme.Content))
		hash := hex.EncodeToString(hashBytes[:])
		sourceURL := "https://github.com/" + candidate.Repository + "/blob/" + readme.CommitSHA + "/" + readme.Path
		if err := s.store.SaveChecked(ctx, candidate.ID, sourceURL, readme.CommitSHA, hash, readme.Content, checkedAt, checkedAt.Add(s.checkInterval)); err != nil {
			failures = append(failures, fmt.Errorf("save README for %s: %w", candidate.ID, err))
			if markErr := s.recordFailure(ctx, candidate, checkedAt); markErr != nil {
				failures = append(failures, markErr)
			}
		}
	}
	if processed > 0 {
		slog.Info("README sync batch finished", "checked", processed, "failures", len(failures))
	}
	return processed, errors.Join(failures...)
}

func (s *Service) recordFailure(ctx context.Context, candidate db.ListReadmeCandidatesRow, checkedAt time.Time) error {
	delay := time.Hour
	if candidate.FailureCount >= 2 {
		delay = 6 * time.Hour
	}
	return s.store.queries.FailReadmeCheck(ctx, db.FailReadmeCheckParams{ProjectID: candidate.ID, NextCheckAt: dateTime(checkedAt.Add(delay))})
}
