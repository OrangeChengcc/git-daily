package projects

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

type Store interface {
	ListProjects(context.Context) ([]db.ProjectCatalog, error)
	ListTags(context.Context) ([]string, error)
	Save(context.Context, string, github.Repository) error
	MarkSyncFailed(context.Context, string) error
	TrySyncLock(context.Context) (func(), bool, error)
}
type GitHubClient interface {
	GetRepository(context.Context, string) (github.Repository, error)
}
type ProjectCache interface {
	Get(context.Context) (ListResponse, string, error)
	Set(context.Context, ListResponse, string) error
	Invalidate(context.Context) error
}
type Service struct {
	store  Store
	github GitHubClient
	cache  ProjectCache
}

func NewService(store Store, client GitHubClient, cache ProjectCache) *Service {
	return &Service{store: store, github: client, cache: cache}
}

func (s *Service) List(ctx context.Context) (ListResponse, error) {
	revision := ""
	if s.cache != nil {
		result, version, err := s.cache.Get(ctx)
		revision = version
		if err == nil {
			return result, nil
		}
	}
	rows, err := s.store.ListProjects(ctx)
	if err != nil {
		return ListResponse{}, err
	}
	tags, err := s.store.ListTags(ctx)
	if err != nil {
		return ListResponse{}, err
	}
	result := ListResponse{Projects: make([]Project, 0, len(rows)), Tags: append([]string{}, tags...), Categories: append([]string{}, tags...)}
	for _, row := range rows {
		p := projectFromRow(row)
		result.Projects = append(result.Projects, p)
		result.Unavailable = result.Unavailable || !p.DataAvailable || row.SyncFailed
	}
	if s.cache != nil {
		if err := s.cache.Set(ctx, result, revision); err != nil {
			slog.Warn("project cache write failed")
		}
	}
	return result, nil
}

// Sync only updates metadata after successful fetches; errors keep last-known good values.
func (s *Service) Sync(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	release, acquired, err := s.store.TrySyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		slog.Info("sync skipped: another instance holds the lock")
		return nil
	}
	defer release()
	rows, err := s.store.ListProjects(ctx)
	if err != nil {
		return err
	}
	// Refresh the least recently attempted repositories first so a failed or
	// rate-limited round does not starve projects at the end of the display list.
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i].SyncAttemptedAt, rows[j].SyncAttemptedAt
		if left.Valid != right.Valid {
			return !left.Valid
		}
		return left.Time.Before(right.Time)
	})
	var failures []error
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		path := row.ID
		if row.GithubFullName.Valid && row.GithubFullName.String != "" {
			path = row.GithubFullName.String
		}
		repo, err := s.github.GetRepository(ctx, path)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				return errors.Join(append(failures, err)...)
			}
			slog.Warn("GitHub sync failed", "project", row.ID, "error", err)
			failures = append(failures, fmt.Errorf("sync failed for %s", row.ID))
			if err := s.store.MarkSyncFailed(ctx, row.ID); err != nil {
				failures = append(failures, fmt.Errorf("record sync failure: %w", err))
			}
		} else if err := s.store.Save(ctx, row.ID, repo); err != nil {
			failures = append(failures, fmt.Errorf("save %s: %w", row.ID, err))
		}
		if s.cache != nil {
			if err := s.cache.Invalidate(ctx); err != nil {
				slog.Warn("project cache invalidation failed; TTL will expire old data")
			}
		}
	}
	slog.Info("GitHub sync finished", "projects", len(rows), "failures", len(failures))
	return errors.Join(failures...)
}

func (s *Service) RunScheduler(ctx context.Context, interval time.Duration) {
	// Run on startup too: first access does not have to trigger a GitHub request.
	s.runSync(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runSync(ctx)
		}
	}
}
func (s *Service) runSync(ctx context.Context) {
	if err := s.Sync(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("GitHub sync incomplete", "error", err)
	}
}
