package description

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
)

func (s *Service) ProcessBatch(ctx context.Context) (int, error) {
	if s.generator == nil {
		return 0, nil
	}
	if err := s.store.EnsureDescriptionJobs(ctx); err != nil {
		return 0, err
	}
	jobs, err := s.store.ClaimDescriptionJobs(ctx, s.batchSize)
	if err != nil || len(jobs) == 0 {
		return 0, err
	}
	eligible := make([]DescriptionJob, 0, len(jobs))
	for _, job := range jobs {
		if strings.TrimSpace(job.Name) == "" && strings.TrimSpace(job.GitHubDescription) == "" && len(job.Topics) == 0 {
			if err := s.store.MarkDescriptionSkipped(ctx, job.ProjectID, job.Attempts, "项目资料不足"); err != nil {
				return 0, err
			}
			continue
		}
		eligible = append(eligible, job)
	}
	if len(eligible) == 0 {
		return 0, nil
	}
	results, generateErr := s.generator.Generate(ctx, eligible)
	if generateErr != nil {
		for _, job := range eligible {
			if err := s.store.MarkDescriptionFailed(ctx, job.ProjectID, job.Attempts, retryDelay(job.Attempts), generateErr.Error()); err != nil {
				return 0, errors.Join(generateErr, err)
			}
		}
		return 0, generateErr
	}

	completed := 0
	var failures []error
	for _, job := range eligible {
		description, ok := results[job.ProjectID]
		if !ok {
			err := fmt.Errorf("missing description result for %s", job.ProjectID)
			failures = append(failures, err)
			if markErr := s.store.MarkDescriptionFailed(ctx, job.ProjectID, job.Attempts, retryDelay(job.Attempts), err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		description = strings.TrimSpace(description)
		if description == "" {
			err := fmt.Errorf("empty description result for %s", job.ProjectID)
			failures = append(failures, err)
			if markErr := s.store.MarkDescriptionFailed(ctx, job.ProjectID, job.Attempts, retryDelay(job.Attempts), err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		if !validDescription(description) {
			err := fmt.Errorf("invalid description result for %s", job.ProjectID)
			failures = append(failures, err)
			if markErr := s.store.MarkDescriptionFailed(ctx, job.ProjectID, job.Attempts, retryDelay(job.Attempts), err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		changed, err := s.store.MarkDescriptionReady(ctx, job.ProjectID, job.Attempts, description)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if changed && s.cache != nil {
			if err := s.cache.Invalidate(ctx); err != nil {
				slog.Warn("project cache invalidation failed after description generation", "project", job.ProjectID, "error", err)
			}
		}
		completed++
	}
	return completed, errors.Join(failures...)
}

func (s *Service) RunScheduler(ctx context.Context, interval time.Duration) {
	if s.generator == nil {
		slog.Info("description generator disabled; DESCRIPTION_API_KEY is empty")
		return
	}
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	for ctx.Err() == nil {
		completed, err := s.ProcessBatch(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Warn("description generation batch incomplete", "error", err)
		}
		wait := interval
		if err == nil && completed > 0 {
			// Drain the backlog without waiting for the polling interval between
			// successful batches. The client still limits each request to one batch.
			wait = time.Second
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func retryDelay(attempts int32) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 6 {
		attempts = 6
	}
	return time.Duration(1<<(attempts-1)) * time.Minute
}

func validDescription(value string) bool {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) < 5 || len(runes) > 10 {
		return false
	}
	han := 0
	for _, r := range runes {
		if unicode.Is(unicode.Han, r) {
			han++
			continue
		}
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
			return false
		}
	}
	return han >= 2
}
