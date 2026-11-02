package favorites

import (
	"context"
	"errors"

	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrProjectNotFound = errors.New("favorite project not found")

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
