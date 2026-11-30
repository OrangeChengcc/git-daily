package application

import (
	"context"
	"errors"
	"fmt"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"log/slog"
	"strings"
	"time"
	"unicode"
)

func (s *Service) ProcessBatch(ctx context.Context) (int, error) {
	if s.generator == nil {
		return 0, nil
	}
	jobs, err := s.store.ClaimDescriptionJobs(ctx, s.batchSize)
	if err != nil || len(jobs) == 0 {
		return 0, err
	}
	claims := make([]projecttasksapp.Claim, len(jobs))
	for i, j := range jobs {
		claims[i] = j.Claim
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.store.Release(releaseCtx, claims); err != nil {
			slog.Warn("release description tasks failed", "error", err)
		}
	}()
	eligible := make([]DescriptionJob, 0, len(jobs))
	for _, job := range jobs {
		if strings.TrimSpace(job.Name) == "" && strings.TrimSpace(job.GitHubDescription) == "" && len(job.Topics) == 0 {
			if err := s.store.MarkDescriptionSkipped(ctx, job, "项目资料不足"); err != nil {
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
			if err := s.store.MarkDescriptionFailed(ctx, job, projecttasksapp.RetryDelay(projecttasksapp.Description, job.Attempts), generateErr.Error()); err != nil {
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
			if markErr := s.store.MarkDescriptionFailed(ctx, job, projecttasksapp.RetryDelay(projecttasksapp.Description, job.Attempts), err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		description = strings.TrimSpace(description)
		if description == "" {
			err := fmt.Errorf("empty description result for %s", job.ProjectID)
			failures = append(failures, err)
			if markErr := s.store.MarkDescriptionFailed(ctx, job, projecttasksapp.RetryDelay(projecttasksapp.Description, job.Attempts), err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		if !validDescription(description) {
			err := fmt.Errorf("invalid description result for %s", job.ProjectID)
			failures = append(failures, err)
			if markErr := s.store.MarkDescriptionFailed(ctx, job, projecttasksapp.RetryDelay(projecttasksapp.Description, job.Attempts), err.Error()); markErr != nil {
				failures = append(failures, markErr)
			}
			continue
		}
		changed, err := s.store.MarkDescriptionReady(ctx, job, description)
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

// ReconcileInputs establishes the current baseline and enqueues changed inputs.
// The scheduler runs it at startup and then once every seven days.
func (s *Service) ReconcileInputs(ctx context.Context) error {
	return s.store.ReconcileDescriptionInputs(ctx)
}
