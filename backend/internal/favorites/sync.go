package favorites

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"gitdaily/api/internal/projects"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrGitHubNotConnected = errors.New("GitHub account is not connected")

type SyncService struct {
	store        *Repository
	tokens       auth.TokenStore
	refresher    auth.TokenRefresher
	stars        *github.StarClient
	projectRepo  *projects.Repository
	projectCache projects.ProjectCache
	mu           sync.Mutex
}

func NewSyncService(store *Repository, tokens auth.TokenStore, refresher auth.TokenRefresher, stars *github.StarClient, projectRepo *projects.Repository, projectCache projects.ProjectCache) *SyncService {
	return &SyncService{store: store, tokens: tokens, refresher: refresher, stars: stars, projectRepo: projectRepo, projectCache: projectCache}
}

func (s *SyncService) Add(ctx context.Context, userID, projectID string) error {
	token, err := s.token(ctx, userID)
	if err != nil {
		return err
	}
	path, err := s.store.githubPath(ctx, projectID)
	if err != nil {
		return err
	}
	if err := s.stars.Star(ctx, token.AccessToken, path); err != nil {
		var authorization github.AuthorizationError
		if errors.As(err, &authorization) {
			_ = s.tokens.RevokeGitHubToken(ctx, userID)
			return ErrGitHubNotConnected
		}
		return err
	}
	return s.SyncUser(ctx, userID)
}

func (s *SyncService) Remove(ctx context.Context, userID, projectID string) error {
	token, err := s.token(ctx, userID)
	if err != nil {
		return err
	}
	path, err := s.store.githubPath(ctx, projectID)
	if err != nil {
		return err
	}
	if err := s.stars.Unstar(ctx, token.AccessToken, path); err != nil {
		var authorization github.AuthorizationError
		if errors.As(err, &authorization) {
			_ = s.tokens.RevokeGitHubToken(ctx, userID)
			return ErrGitHubNotConnected
		}
		return err
	}
	return s.SyncUser(ctx, userID)
}

func (s *SyncService) SyncUser(ctx context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, err := s.token(ctx, userID)
	if err != nil {
		return err
	}
	started := time.Now().UTC()
	items, err := s.stars.ListStarred(ctx, token.AccessToken)
	if err != nil {
		var authorization github.AuthorizationError
		if errors.As(err, &authorization) {
			_ = s.tokens.RevokeGitHubToken(ctx, userID)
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
	if s.tokens == nil || s.stars == nil {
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
	ids, err := s.tokens.ListGitHubTokenUserIDs(ctx)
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

func (s *SyncService) token(ctx context.Context, userID string) (auth.GitHubToken, error) {
	if s.tokens == nil || s.stars == nil {
		return auth.GitHubToken{}, ErrGitHubNotConnected
	}
	token, err := s.tokens.GetGitHubToken(ctx, userID)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			return auth.GitHubToken{}, ErrGitHubNotConnected
		}
		return auth.GitHubToken{}, err
	}
	if token.AccessTokenExpiresAt != nil && time.Now().Add(time.Minute).After(*token.AccessTokenExpiresAt) && token.RefreshToken != "" && s.refresher != nil {
		refreshed, refreshErr := s.refresher.RefreshToken(ctx, token.RefreshToken)
		if refreshErr != nil {
			return auth.GitHubToken{}, refreshErr
		}
		if refreshed.RefreshToken == "" {
			refreshed.RefreshToken = token.RefreshToken
		}
		if err := s.tokens.SaveGitHubToken(ctx, userID, refreshed); err != nil {
			return auth.GitHubToken{}, err
		}
		token = refreshed
	}
	return token, nil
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
