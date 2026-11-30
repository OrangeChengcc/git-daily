package application

import (
	"context"
	"errors"
	"fmt"
	identityapi "gitdaily/api/internal/contexts/auth/contracts"
	"gitdaily/api/internal/contracts/github"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"
)

type SyncService struct {
	store        SyncStore
	stars        StarOperations
	projectRepo  ProjectWriter
	projectCache ProjectInvalidator
	mu           sync.Mutex
	users        map[string]*userOperation
}

type userOperation struct {
	gate *semaphore.Weighted
	refs int
}

func NewSyncService(store SyncStore, starService StarOperations, projectRepo ProjectWriter, projectCache ProjectInvalidator) *SyncService {
	return &SyncService{store: store, stars: starService, projectRepo: projectRepo, projectCache: projectCache}
}

func (s *SyncService) Add(ctx context.Context, userID, projectID string) error {
	unlock, err := s.lockUser(ctx, userID)
	if err != nil {
		return err
	}
	defer unlock()
	if s.stars == nil {
		return ErrGitHubNotConnected
	}
	path, err := s.store.GitHubPath(ctx, projectID)
	if err != nil {
		return err
	}
	if err := s.stars.Add(ctx, userID, path); err != nil {
		if errors.Is(err, identityapi.ErrNotConnected) {
			return ErrGitHubNotConnected
		}
		return err
	}
	return s.store.Add(ctx, userID, projectID)
}

func (s *SyncService) Remove(ctx context.Context, userID, projectID string) error {
	unlock, err := s.lockUser(ctx, userID)
	if err != nil {
		return err
	}
	defer unlock()
	if s.stars == nil {
		return ErrGitHubNotConnected
	}
	path, err := s.store.GitHubPath(ctx, projectID)
	if err != nil {
		return err
	}
	if err := s.stars.Remove(ctx, userID, path); err != nil {
		if errors.Is(err, identityapi.ErrNotConnected) {
			return ErrGitHubNotConnected
		}
		return err
	}
	return s.store.Remove(ctx, userID, projectID)
}

func (s *SyncService) SyncUser(ctx context.Context, userID string) error {
	if s.stars == nil {
		return ErrGitHubNotConnected
	}
	unlock, err := s.lockUser(ctx, userID)
	if err != nil {
		return err
	}
	defer unlock()
	started := time.Now().UTC()
	items, err := s.stars.List(ctx, userID)
	if err != nil {
		if errors.Is(err, identityapi.ErrNotConnected) {
			return ErrGitHubNotConnected
		}
		return err
	}
	publicItems := make([]github.StarredRepository, 0, len(items))
	for _, item := range items {
		if item.Repository.Visibility == "public" {
			publicItems = append(publicItems, item)
		} else if s.projectRepo != nil && (item.Repository.Visibility == "private" || item.Repository.Visibility == "internal") {
			id, err := s.store.FindProject(ctx, item.Repository.ID, item.Repository.FullName)
			if err == nil {
				if err := s.projectRepo.Save(ctx, id, item.Repository); err != nil {
					return err
				}
			} else if !errors.Is(err, ErrProjectNotFound) {
				return err
			}
		}
	}
	items = publicItems
	if batchStore, ok := s.store.(BatchSyncStore); ok && s.projectRepo != nil {
		return s.syncUserBatch(ctx, userID, items, started, batchStore)
	}
	for _, item := range items {
		projectID, err := s.EnsureProject(ctx, item.Repository)
		if err != nil {
			return err
		}
		if err := s.store.AddSynced(ctx, userID, projectID, item.StarredAt); err != nil {
			return err
		}
	}
	return s.store.RemoveMissing(ctx, userID, started)
}

func (s *SyncService) syncUserBatch(ctx context.Context, userID string, items []github.StarredRepository, started time.Time, store BatchSyncStore) error {
	resolvedRows, err := store.FindProjects(ctx, items)
	if err != nil {
		return err
	}
	byGitHubID := make(map[int64]string, len(resolvedRows))
	byPath := make(map[string]string, len(resolvedRows))
	for _, row := range resolvedRows {
		if row.GitHubID > 0 {
			byGitHubID[row.GitHubID] = row.ProjectID
		}
		if row.RepositoryPath != "" {
			byPath[strings.ToLower(row.RepositoryPath)] = row.ProjectID
		}
	}
	favorites := make([]SyncedFavorite, 0, len(items))
	imported := false
	for _, item := range items {
		projectID := byGitHubID[item.Repository.ID]
		if projectID == "" {
			projectID = byPath[strings.ToLower(item.Repository.FullName)]
		}
		if projectID == "" {
			projectID, err = s.ensureProjectWithoutInvalidation(ctx, item.Repository)
			if err != nil {
				return err
			}
			imported = true
		}
		favorites = append(favorites, SyncedFavorite{ProjectID: projectID, StarredAt: item.StarredAt})
	}
	if err := store.AddSyncedBatch(ctx, userID, favorites); err != nil {
		return err
	}
	if imported && s.projectCache != nil {
		if err := s.projectCache.Invalidate(ctx); err != nil {
			slog.Warn("project cache invalidation failed after GitHub Star import")
		}
	}
	return store.RemoveMissing(ctx, userID, started)
}

// Serialize a user's upstream write and local update with full reconciliation.
// Other users proceed independently; canceled waiters release their map entry.
func (s *SyncService) lockUser(ctx context.Context, userID string) (func(), error) {
	s.mu.Lock()
	if s.users == nil {
		s.users = make(map[string]*userOperation)
	}
	op := s.users[userID]
	if op == nil {
		op = &userOperation{gate: semaphore.NewWeighted(1)}
		s.users[userID] = op
	}
	op.refs++
	s.mu.Unlock()
	releaseRef := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		op.refs--
		if op.refs == 0 {
			delete(s.users, userID)
		}
	}
	if err := op.gate.Acquire(ctx, 1); err != nil {
		releaseRef()
		return nil, err
	}
	return func() { op.gate.Release(1); releaseRef() }, nil
}

func (s *SyncService) EnsureProject(ctx context.Context, repo github.Repository) (string, error) {
	return s.ensureProjectWithInvalidation(ctx, repo, true)
}

func (s *SyncService) ensureProjectWithoutInvalidation(ctx context.Context, repo github.Repository) (string, error) {
	return s.ensureProjectWithInvalidation(ctx, repo, false)
}

func (s *SyncService) ensureProjectWithInvalidation(ctx context.Context, repo github.Repository, invalidate bool) (string, error) {
	if repo.Visibility != "public" {
		return "", ErrProjectNotFound
	}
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
	if invalidate && s.projectCache != nil {
		if err := s.projectCache.Invalidate(ctx); err != nil {
			slog.Warn("project cache invalidation failed after GitHub Star import")
		}
	}
	return projectID, nil
}
