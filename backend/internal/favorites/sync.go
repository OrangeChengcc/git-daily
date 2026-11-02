package favorites

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/stars"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrGitHubNotConnected = errors.New("GitHub account is not connected")

type SyncService struct {
	store        *Repository
	stars        *stars.Service
	projectRepo  *projects.Repository
	projectCache projects.ProjectCache
}

func NewSyncService(store *Repository, starService *stars.Service, projectRepo *projects.Repository, projectCache projects.ProjectCache) *SyncService {
	return &SyncService{store: store, stars: starService, projectRepo: projectRepo, projectCache: projectCache}
}

func (s *SyncService) Add(ctx context.Context, userID, projectID string) error {
	path, err := s.store.githubPath(ctx, projectID)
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
	path, err := s.store.githubPath(ctx, projectID)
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
		starredAt := pgtype.Timestamptz{}
		if !item.StarredAt.IsZero() {
			starredAt = pgtype.Timestamptz{Time: item.StarredAt, Valid: true}
		}
		if err := s.store.addWithStarredAt(ctx, userID, projectID, starredAt); err != nil {
			return err
		}
	}
	return s.store.removeMissing(ctx, userID, started)
}

func (s *SyncService) RunScheduler(ctx context.Context, interval time.Duration) {
	if s.stars == nil {
		return
	}
	s.runAll(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runAll(ctx)
		}
	}
}

func (s *SyncService) runAll(ctx context.Context) {
	ids, err := s.stars.UserIDs(ctx)
	if err != nil {
		slog.Warn("GitHub favorites sync could not list users", "error", err)
		return
	}
	for _, userID := range ids {
		if err := s.SyncUser(ctx, userID); err != nil && ctx.Err() == nil {
			slog.Warn("GitHub favorites sync failed", "user_id", userID, "error", err)
		}
	}
}

func (s *SyncService) ensureProject(ctx context.Context, repo github.Repository) (string, error) {
	if s.projectRepo == nil {
		return repo.FullName, nil
	}
	projectID, err := s.store.findProject(ctx, repo.ID, repo.FullName)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := s.store.ensureCategory(ctx, "未分类"); err != nil {
			return "", err
		}
		if err := s.store.insertProject(ctx, repo, "未分类"); err != nil {
			return "", err
		}
		projectID, err = s.store.findProject(ctx, repo.ID, repo.FullName)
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

func (r *Repository) addWithStarredAt(ctx context.Context, userID, projectID string, starredAt pgtype.Timestamptz) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	return r.queries.AddUserFavoriteWithStarredAt(ctx, db.AddUserFavoriteWithStarredAtParams{UserID: id, ProjectID: projectID, StarredAt: starredAt})
}

func (r *Repository) removeMissing(ctx context.Context, userID string, started time.Time) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	return r.queries.RemoveMissingGitHubFavorites(ctx, db.RemoveMissingGitHubFavoritesParams{UserID: id, SyncStartedAt: pgtype.Timestamptz{Time: started, Valid: true}})
}

func (r *Repository) findProject(ctx context.Context, githubID int64, path string) (string, error) {
	return r.queries.FindProjectIDForGitHubStar(ctx, db.FindProjectIDForGitHubStarParams{GithubID: githubID, RepositoryPath: path})
}

func (r *Repository) githubPath(ctx context.Context, projectID string) (string, error) {
	return r.queries.GitHubPathForProject(ctx, projectID)
}

func (r *Repository) ensureCategory(ctx context.Context, category string) error {
	return r.queries.EnsureFavoriteCategory(ctx, category)
}

func (r *Repository) insertProject(ctx context.Context, repo github.Repository, category string) error {
	return r.queries.InsertFavoriteProject(ctx, db.InsertFavoriteProjectParams{ID: repo.FullName, GithubID: pgtype.Int8{Int64: repo.ID, Valid: true}, GithubName: pgtype.Text{String: repo.Name, Valid: true}, GithubFullName: pgtype.Text{String: repo.FullName, Valid: true}, Category: category})
}
