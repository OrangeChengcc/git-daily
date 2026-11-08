package projects

import (
	"context"
	"gitdaily/api/internal/github"
	"log/slog"
	"time"

	"golang.org/x/sync/singleflight"
)

type Service struct {
	pause           github.SyncPause
	store           Store
	github          GitHubClient
	cache           ProjectCache
	batchSize       int32
	checkInterval   time.Duration
	requestInterval time.Duration
	now             func() time.Time
	reads           singleflight.Group
}

func NewService(store Store, client GitHubClient, cache ProjectCache) *Service {
	return &Service{pause: &github.Pause{}, store: store, github: client, cache: cache, batchSize: 50, checkInterval: 24 * time.Hour, requestInterval: 300 * time.Millisecond, now: time.Now}
}

func (s *Service) List(ctx context.Context) (ListResult, error) {
	call := s.reads.DoChan("all", func() (any, error) {
		// A cancelled client must not cancel another client sharing the read.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return s.readThrough(readCtx)
	})
	select {
	case <-ctx.Done():
		return ListResult{}, ctx.Err()
	case result := <-call:
		if result.Err != nil {
			return ListResult{}, result.Err
		}
		return result.Val.(ListResult), nil
	}
}

func (s *Service) readThrough(ctx context.Context) (ListResult, error) {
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
		return ListResult{}, err
	}
	result := ListResult{Projects: make([]Project, 0, len(rows))}
	for _, row := range rows {
		p := row.Project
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

// UsePause configures the shared pause before starting background workers.
func (s *Service) UsePause(pause github.SyncPause) {
	if pause != nil {
		s.pause = pause
	}
}
