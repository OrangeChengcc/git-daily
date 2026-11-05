package favorites

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/stars"
)

type SyncService struct {
	store        SyncStore
	stars        StarOperations
	projectRepo  ProjectWriter
	projectCache ProjectInvalidator
}

func NewSyncService(store SyncStore, starService StarOperations, projectRepo ProjectWriter, projectCache ProjectInvalidator) *SyncService {
	return &SyncService{store: store, stars: starService, projectRepo: projectRepo, projectCache: projectCache}
}

func (s *SyncService) Add(ctx context.Context, userID, projectID string) error {
	path, err := s.store.GitHubPath(ctx, projectID)
	if err != nil {
		return err
	}
	if err := s.stars.Add(ctx, userID, path); err != nil {
		if errors.Is(err, stars.ErrNotConnected) {
			return ErrGitHubNotConnected
		}
		return err
	}
	return s.SyncUser(ctx, userID)
}

func (s *SyncService) Remove(ctx context.Context, userID, projectID string) error {
	path, err := s.store.GitHubPath(ctx, projectID)
	if err != nil {
		return err
	}
	if err := s.stars.Remove(ctx, userID, path); err != nil {
		if errors.Is(err, stars.ErrNotConnected) {
			return ErrGitHubNotConnected
		}
		return err
	}
	return s.SyncUser(ctx, userID)
}

func (s *SyncService) SyncUser(ctx context.Context, userID string) error {
	if s.stars == nil {
		return ErrGitHubNotConnected
	}
	unlock := s.stars.Lock()
	defer unlock()
	started := time.Now().UTC()
	items, err := s.stars.List(ctx, userID)
	if err != nil {
		if errors.Is(err, stars.ErrNotConnected) {
			return ErrGitHubNotConnected
		}
		return err
	}
	for _, item := range items {
		projectID, err := s.ensureProject(ctx, item.Repository)
		if err != nil {
			return err
		}
		if err := s.store.AddSynced(ctx, userID, projectID, item.StarredAt); err != nil {
			return err
		}
	}
	return s.store.RemoveMissing(ctx, userID, started)
}

func (s *SyncService) ensureProject(ctx context.Context, repo github.Repository) (string, error) {
	if s.projectRepo == nil {
		return repo.FullName, nil
	}
	projectID, err := s.store.FindProject(ctx, repo.ID, repo.FullName)
	// Existing metadata is refreshed by the due worker, not by every user's
	// Star-list synchronization (whose repository payload may be incomplete).
	if err == nil {
		return projectID, nil
	}
	if errors.Is(err, ErrProjectNotFound) {
		if err := s.store.InsertProject(ctx, repo); err != nil {
			return "", err
		}
		projectID, err = s.store.FindProject(ctx, repo.ID, repo.FullName)
	}
	if err != nil {
		return "", err
	}
	if err := s.projectRepo.Save(ctx, projectID, repo); err != nil {
		return "", fmt.Errorf("save starred project %s: %w", repo.FullName, err)
	}
	if s.projectCache != nil {
		if err := s.projectCache.Invalidate(ctx); err != nil {
			slog.Warn("project cache invalidation failed after GitHub Star import")
		}
	}
	return projectID, nil
}
