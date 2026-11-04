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
)

type GitHubReader interface {
	GetREADME(context.Context, string) (github.README, error)
}

type Service struct {
	store  *Repository
	github GitHubReader
}

func NewService(store *Repository, githubReader GitHubReader) *Service {
	return &Service{store: store, github: githubReader}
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
	if s.github == nil {
		return nil
	}
	candidates, err := s.store.ListCandidates(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		if candidate.FetchedAt.Valid && candidate.GithubUpdatedAt.Valid && !candidate.GithubUpdatedAt.Time.After(candidate.FetchedAt.Time) {
			continue
		}
		readme, err := s.github.GetREADME(ctx, candidate.Repository)
		if err != nil {
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				return err
			}
			failures = append(failures, fmt.Errorf("README fetch failed for %s", candidate.ID))
			continue
		}
		hashBytes := sha256.Sum256([]byte(readme.Content))
		hash := hex.EncodeToString(hashBytes[:])
		// Save even unchanged text: a new commit/path changes relative media
		// URLs, and fetched_at must advance to avoid fetching it every round.
		sourceURL := "https://github.com/" + candidate.Repository + "/blob/" + readme.CommitSHA + "/" + readme.Path
		if err := s.store.Save(ctx, candidate.ID, sourceURL, readme.CommitSHA, hash, readme.Content, ExtractMedia(readme.Content, candidate.Repository, readme.CommitSHA, readme.Path)); err != nil {
			failures = append(failures, fmt.Errorf("save README for %s", candidate.ID))
		}
	}
	return errors.Join(failures...)
}
