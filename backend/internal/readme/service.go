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
	"github.com/jackc/pgx/v5"
)

type GitHubReader interface {
	GetREADME(context.Context, string) (github.README, error)
}

type Summarizer interface {
	Summarize(context.Context, string) (string, error)
	Model() string
}

type CacheInvalidator interface {
	Invalidate(context.Context) error
}

type Service struct {
	store      *Repository
	github     GitHubReader
	summarizer Summarizer
	cache      CacheInvalidator
}

func NewService(store *Repository, githubReader GitHubReader, summarizer Summarizer, cache CacheInvalidator) *Service {
	return &Service{store: store, github: githubReader, summarizer: summarizer, cache: cache}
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
	if err := s.SyncReadmes(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("README sync incomplete", "error", err)
	}
	if err := s.ProcessSummaries(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("README summary processing incomplete", "error", err)
	}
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
		existing, err := s.store.Get(ctx, candidate.ID)
		if err == nil && existing.ContentHash == hash {
			continue
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			failures = append(failures, fmt.Errorf("read README state for %s", candidate.ID))
			continue
		}
		sourceURL := "https://github.com/" + candidate.Repository + "/blob/" + readme.CommitSHA + "/" + readme.Path
		if err := s.store.Save(ctx, candidate.ID, sourceURL, readme.CommitSHA, hash, readme.Content, ExtractMedia(readme.Content, candidate.Repository, readme.CommitSHA, readme.Path)); err != nil {
			failures = append(failures, fmt.Errorf("save README for %s", candidate.ID))
		}
	}
	return errors.Join(failures...)
}

func (s *Service) ProcessSummaries(ctx context.Context) error {
	if s.summarizer == nil {
		return nil
	}
	jobs, err := s.store.Claim(ctx, 2)
	if err != nil {
		return err
	}
	var failures []error
	for _, job := range jobs {
		readme, err := s.store.Get(ctx, job.ProjectID)
		if err == nil && readme.ContentHash == job.ReadmeHash {
			var summary string
			summary, err = s.summarizer.Summarize(ctx, readme.Content)
			if err == nil {
				err = s.store.SaveSummary(ctx, job, summary, s.summarizer.Model())
				if err == nil && s.cache != nil {
					if cacheErr := s.cache.Invalidate(ctx); cacheErr != nil {
						slog.Warn("project cache invalidation failed after README summary")
					}
				}
			}
		} else if err == nil {
			// A newer README has its own deduplicated job. The old job is stale,
			// so discard it instead of retrying forever.
			if discardErr := s.store.Discard(ctx, job.ID); discardErr != nil {
				failures = append(failures, discardErr)
			}
			continue
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("summary failed for %s", job.ProjectID))
			if markErr := s.store.Fail(ctx, job.ID, job.Attempts, err); markErr != nil {
				failures = append(failures, markErr)
			}
		}
	}
	return errors.Join(failures...)
}
