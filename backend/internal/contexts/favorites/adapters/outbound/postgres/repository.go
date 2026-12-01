package postgres

import (
	"context"
	"database/sql"
	"errors"
	"gitdaily/api/internal/contexts/favorites/application/favoriteerr"
	"gitdaily/api/internal/contexts/favorites/application/syncfavorites"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	"gitdaily/api/internal/shared/github"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
)

type Repository struct {
	queries *queries
}

func NewRepository(database *gorm.DB) *Repository {
	return &Repository{queries: newQueries(database)}
}

func (r *Repository) Lock(ctx context.Context, userID string) (func(), error) {
	tx := r.queries.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(current_schema()), hashtext(?))", "favorites:"+userID).Error; err != nil {
		_ = tx.Rollback().Error
		return nil, err
	}
	return func() { _ = tx.Rollback().Error }, nil
}

func (r *Repository) List(ctx context.Context, userID string) ([]string, error) {
	id, err := uuid(userID)
	if err != nil {
		return nil, err
	}
	items, err := r.queries.ListUserFavoriteProjectIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []string{}
	}
	return items, nil
}

func (r *Repository) Add(ctx context.Context, userID, projectID string) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	exists, err := r.queries.ProjectExists(ctx, projectID)
	if err != nil {
		return err
	}
	if !exists {
		return favoriteerr.ErrProjectNotFound
	}
	return r.queries.AddUserFavorite(ctx, addUserFavoriteParams{UserID: id, ProjectID: projectID})
}

func (r *Repository) Remove(ctx context.Context, userID, projectID string) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	return r.queries.RemoveUserFavorite(ctx, removeUserFavoriteParams{UserID: id, ProjectID: projectID})
}

func uuid(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		return pgtype.UUID{}, err
	}
	return id, nil
}

func (r *Repository) AddSynced(ctx context.Context, userID, projectID string, starredAt time.Time) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	return r.queries.AddUserFavoriteWithStarredAt(ctx, addUserFavoriteWithStarredAtParams{UserID: id, ProjectID: projectID, StarredAt: pgtype.Timestamptz{Time: starredAt, Valid: !starredAt.IsZero()}})
}

func (r *Repository) RemoveMissing(ctx context.Context, userID string, started time.Time) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	return r.queries.RemoveMissingGitHubFavorites(ctx, removeMissingGitHubFavoritesParams{UserID: id, SyncStartedAt: pgtype.Timestamptz{Time: started, Valid: true}})
}

func (r *Repository) FindProject(ctx context.Context, githubID int64, path string) (string, error) {
	id, err := r.queries.FindProjectIDForGitHubStar(ctx, findProjectIDForGitHubStarParams{GithubID: githubID, RepositoryPath: path})
	if errors.Is(err, sql.ErrNoRows) {
		return "", favoriteerr.ErrProjectNotFound
	}
	return id, err
}

func (r *Repository) FindProjects(ctx context.Context, items []favoritesapi.StarredRepository) ([]syncfavorites.ResolvedProject, error) {
	if len(items) == 0 {
		return []syncfavorites.ResolvedProject{}, nil
	}
	githubIDs := make([]int64, 0, len(items))
	paths := make([]string, 0, len(items))
	for _, item := range items {
		githubIDs = append(githubIDs, item.Repository.ID)
		paths = append(paths, item.Repository.FullName)
	}
	rows, err := r.queries.FindFavoriteProjectMatches(ctx, githubIDs, paths)
	if err != nil {
		return nil, err
	}
	resolved := make([]syncfavorites.ResolvedProject, 0, len(rows))
	for _, row := range rows {
		resolved = append(resolved, syncfavorites.ResolvedProject{GitHubID: row.GithubID.Int64, RepositoryPath: row.Repository, ProjectID: row.ID})
	}
	return resolved, nil
}

func (r *Repository) AddSyncedBatch(ctx context.Context, userID string, items []syncfavorites.SyncedFavorite) error {
	if len(items) == 0 {
		return nil
	}
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	rows := make([]userFavoriteRow, len(items))
	for i, item := range items {
		starredAt := pgtype.Timestamptz{Time: item.StarredAt, Valid: !item.StarredAt.IsZero()}
		createdAt := starredAt
		if !createdAt.Valid {
			createdAt = pgtype.Timestamptz{Time: now, Valid: true}
		}
		rows[i] = userFavoriteRow{
			UserID: id, ProjectID: item.ProjectID, CreatedAt: createdAt,
			GithubStarredAt: starredAt, LastGithubSeenAt: pgtype.Timestamptz{Time: now, Valid: true},
		}
	}
	return r.queries.AddUserFavoritesWithStarredAt(ctx, rows)
}

func (r *Repository) GitHubPath(ctx context.Context, projectID string) (string, error) {
	return r.queries.GitHubPathForProject(ctx, projectID)
}

func (r *Repository) InsertProject(ctx context.Context, repo github.Repository) error {
	return r.queries.InsertFavoriteProject(ctx, insertFavoriteProjectParams{ID: repo.FullName, GithubID: pgtype.Int8{Int64: repo.ID, Valid: true}, GithubName: pgtype.Text{String: repo.Name, Valid: true}, GithubFullName: pgtype.Text{String: repo.FullName, Valid: true}})
}
