package syncfavorites

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gitdaily/api/internal/contexts/favorites/application/favoriteerr"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	"gitdaily/api/internal/shared/github"
)

func (u *UseCase) syncUserBatch(ctx context.Context, userID string, items []favoritesapi.StarredRepository, started time.Time, store BatchSyncStore) error {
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
			projectID, err = u.ensureProjectWithoutInvalidation(ctx, item.Repository)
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
	if imported && u.projectCache != nil {
		if err := u.projectCache.Invalidate(ctx); err != nil {
			slog.Warn("project cache invalidation failed after GitHub Star import")
		}
	}
	return store.RemoveMissing(ctx, userID, started)
}

func (u *UseCase) EnsureProject(ctx context.Context, repo github.Repository) (string, error) {
	return u.ensureProjectWithInvalidation(ctx, repo, true)
}

func (u *UseCase) ensureProjectWithoutInvalidation(ctx context.Context, repo github.Repository) (string, error) {
	return u.ensureProjectWithInvalidation(ctx, repo, false)
}

func (u *UseCase) ensureProjectWithInvalidation(ctx context.Context, repo github.Repository, invalidate bool) (string, error) {
	if repo.Visibility != "public" {
		return "", favoriteerr.ErrProjectNotFound
	}
	if u.projectRepo == nil {
		return repo.FullName, nil
	}
	projectID, err := u.store.FindProject(ctx, repo.ID, repo.FullName)
	// Existing metadata is refreshed by the due worker, not by every user's
	// Star-list synchronization (whose repository payload may be incomplete).
	if err == nil {
		return projectID, nil
	}
	if errors.Is(err, favoriteerr.ErrProjectNotFound) {
		if err := u.store.InsertProject(ctx, repo); err != nil {
			return "", err
		}
		projectID, err = u.store.FindProject(ctx, repo.ID, repo.FullName)
	}
	if err != nil {
		return "", err
	}
	if err := u.projectRepo.Save(ctx, projectID, repo); err != nil {
		return "", fmt.Errorf("save starred project %s: %w", repo.FullName, err)
	}
	if invalidate && u.projectCache != nil {
		if err := u.projectCache.Invalidate(ctx); err != nil {
			slog.Warn("project cache invalidation failed after GitHub Star import")
		}
	}
	return projectID, nil
}
