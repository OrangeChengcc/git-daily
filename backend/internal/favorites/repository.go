package favorites

import (
	"context"
	"errors"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: db.New(pool)}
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
		return ErrProjectNotFound
	}
	return r.queries.AddUserFavorite(ctx, db.AddUserFavoriteParams{UserID: id, ProjectID: projectID})
}

func (r *Repository) Remove(ctx context.Context, userID, projectID string) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	return r.queries.RemoveUserFavorite(ctx, db.RemoveUserFavoriteParams{UserID: id, ProjectID: projectID})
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
	return r.queries.AddUserFavoriteWithStarredAt(ctx, db.AddUserFavoriteWithStarredAtParams{UserID: id, ProjectID: projectID, StarredAt: pgtype.Timestamptz{Time: starredAt, Valid: !starredAt.IsZero()}})
}

func (r *Repository) RemoveMissing(ctx context.Context, userID string, started time.Time) error {
	id, err := uuid(userID)
	if err != nil {
		return err
	}
	return r.queries.RemoveMissingGitHubFavorites(ctx, db.RemoveMissingGitHubFavoritesParams{UserID: id, SyncStartedAt: pgtype.Timestamptz{Time: started, Valid: true}})
}

func (r *Repository) FindProject(ctx context.Context, githubID int64, path string) (string, error) {
	id, err := r.queries.FindProjectIDForGitHubStar(ctx, db.FindProjectIDForGitHubStarParams{GithubID: githubID, RepositoryPath: path})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrProjectNotFound
	}
	return id, err
}

func (r *Repository) GitHubPath(ctx context.Context, projectID string) (string, error) {
	return r.queries.GitHubPathForProject(ctx, projectID)
}

func (r *Repository) InsertProject(ctx context.Context, repo github.Repository) error {
	return r.queries.InsertFavoriteProject(ctx, db.InsertFavoriteProjectParams{ID: repo.FullName, GithubID: pgtype.Int8{Int64: repo.ID, Valid: true}, GithubName: pgtype.Text{String: repo.Name, Valid: true}, GithubFullName: pgtype.Text{String: repo.FullName, Valid: true}})
}
