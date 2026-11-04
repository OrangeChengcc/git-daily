package projects

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

type Store interface {
	ListProjects(context.Context) ([]db.ProjectCatalog, error)
	ListTags(context.Context) ([]string, error)
	ListSyncCandidates(context.Context, time.Time, int32) ([]db.ListProjectSyncCandidatesRow, error)
	SaveChecked(context.Context, string, github.Repository, time.Time, time.Time) (bool, error)
	RecordSyncFailure(context.Context, string, time.Time, time.Time) (bool, error)
	SyncPausedUntil(context.Context) (time.Time, error)
	PauseSync(context.Context, time.Time) error
	TrySyncLock(context.Context) (func(), bool, error)
}
type GitHubClient interface {
	GetRepository(context.Context, string) (github.Repository, error)
	GetRepositoryByID(context.Context, int64) (github.Repository, error)
}
type ProjectCache interface {
	Get(context.Context) (ListResponse, string, error)
	Set(context.Context, ListResponse, string) error
	Invalidate(context.Context) error
}
type Service struct {
	store           Store
	github          GitHubClient
	cache           ProjectCache
	batchSize       int32
	checkInterval   time.Duration
	requestInterval time.Duration
	now             func() time.Time
}

func NewService(store Store, client GitHubClient, cache ProjectCache) *Service {
	return &Service{store: store, github: client, cache: cache, batchSize: 50, checkInterval: 24 * time.Hour, requestInterval: 300 * time.Millisecond, now: time.Now}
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

func (s *Service) Configure(batchSize int32, checkInterval time.Duration) {
	s.batchSize, s.checkInterval = batchSize, checkInterval
}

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
	paused, err := s.store.SyncPausedUntil(ctx)
	if err != nil {
		return err
	}
	if paused.After(s.now()) {
		return nil
	}
	rows, err := s.store.ListSyncCandidates(ctx, s.now(), s.batchSize)
	if err != nil {
		return err
	}
	dirty := false
	defer func() {
		if dirty && s.cache != nil {
			cacheCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer done()
			if err := s.cache.Invalidate(cacheCtx); err != nil {
				slog.Warn("project cache invalidation failed; TTL will expire old data")
			}
		}
	}()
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
		var repo github.Repository
		if row.GithubID.Valid && row.GithubID.Int64 > 0 {
			repo, err = s.github.GetRepositoryByID(ctx, row.GithubID.Int64)
		} else {
			repo, err = s.github.GetRepository(ctx, row.Repository)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		checkedAt := s.now()
		if err == nil {
			var changed bool
			changed, err = s.store.SaveChecked(ctx, row.ID, repo, checkedAt, checkedAt.Add(s.checkInterval))
			dirty = dirty || changed
		}
		if err != nil {
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				resume := limited.RetryAt
				if !resume.After(checkedAt) {
					resume = checkedAt.Add(time.Minute)
				}
				return errors.Join(append(failures, err, s.store.PauseSync(ctx, resume))...)
			}
			failures = append(failures, fmt.Errorf("sync %s: %w", row.ID, err))
			delay := time.Hour
			if row.FailureCount >= 2 {
				delay = 6 * time.Hour
			}
			changed, markErr := s.store.RecordSyncFailure(ctx, row.ID, checkedAt, checkedAt.Add(delay))
			dirty = dirty || changed
			if markErr != nil {
				failures = append(failures, markErr)
			}
		}
	}
	if len(rows) > 0 {
		slog.Info("GitHub metadata sync batch finished", "projects", len(rows), "failures", len(failures))
	}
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
