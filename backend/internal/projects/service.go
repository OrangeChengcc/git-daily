package projects

import (
	"context"
	"log/slog"
	"time"
)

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

func (s *Service) List(ctx context.Context) (ListResult, error) {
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
