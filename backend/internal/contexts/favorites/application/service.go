package application

import (
	"context"
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type Service struct {
	store    Store
	sync     *SyncService
	projects ProjectReader
}

func NewService(store Store, sync *SyncService, projects ProjectReader) *Service {
	return &Service{store: store, sync: sync, projects: projects}
}

// ListProjects reads only this user's saved catalog entries, without a GitHub request.
func (s *Service) ListProjects(ctx context.Context, userID string) (ProjectListResult, error) {
	ids, err := s.store.List(ctx, userID)
	if err != nil {
		return ProjectListResult{}, err
	}
	result := ProjectListResult{Projects: make([]catalogapi.Project, 0, len(ids))}
	if len(ids) == 0 {
		return result, nil
	}
	items, err := s.projects.ProjectsByIDs(ctx, ids)
	if err != nil {
		return ProjectListResult{}, err
	}
	byID := make(map[string]catalogapi.Project, len(items))
	for _, project := range items {
		byID[project.ID] = project
	}
	for _, id := range ids {
		if project, exists := byID[id]; exists {
			result.Projects = append(result.Projects, project)
		}
	}
	return result, nil
}
func (s *Service) List(ctx context.Context, userID string) (ListResult, error) {
	ids, err := s.store.List(ctx, userID)
	return ListResult{ProjectIDs: ids}, err
}

func (s *Service) Add(ctx context.Context, userID, projectID string) error {
	if s.sync != nil {
		return s.sync.Add(ctx, userID, projectID)
	}
	return s.store.Add(ctx, userID, projectID)
}

func (s *Service) Remove(ctx context.Context, userID, projectID string) error {
	if s.sync != nil {
		return s.sync.Remove(ctx, userID, projectID)
	}
	return s.store.Remove(ctx, userID, projectID)
}

func (s *Service) Sync(ctx context.Context, userID string) error {
	if s.sync == nil {
		return ErrSyncNotConfigured
	}
	return s.sync.SyncUser(ctx, userID)
}
