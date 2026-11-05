package auth

import (
	"context"
	"errors"

	db "gitdaily/api/internal/platform/postgres/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

func (r *Repository) Upsert(ctx context.Context, p Profile) (User, error) {
	params := db.UpdateGitHubUserParams{
		GithubID: p.ID, GithubLogin: p.Login, DisplayName: nullableText(p.Name), AvatarUrl: nullableText(p.AvatarURL),
	}
	row, err := r.queries.UpdateGitHubUser(ctx, params)
	if err == nil {
		return userFromRow(row), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return User{}, err
	}
	// Serialize new registrations with a dedicated transaction lock. The second lookup handles
	// simultaneous first logins for the same GitHub account without consuming an ordinal.
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	if err := queries.LockRegistrations(ctx); err != nil {
		return User{}, err
	}
	row, err = queries.UpdateGitHubUser(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		number, err := queries.NextRegistrationNumber(ctx)
		if err != nil {
			return User{}, err
		}
		row, err = queries.CreateGitHubUser(ctx, db.CreateGitHubUserParams{
			GithubID: p.ID, GithubLogin: p.Login, DisplayName: nullableText(p.Name), AvatarUrl: nullableText(p.AvatarURL), RegistrationNumber: number,
		})
		if err != nil {
			return User{}, err
		}
		if err := queries.RecordSiteRegistration(ctx); err != nil {
			return User{}, err
		}
	} else if err != nil {
		return User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}
	return userFromRow(row), nil
}

func (r *Repository) Get(ctx context.Context, id string) (User, error) {
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil {
		return User{}, ErrNotFound
	}
	row, err := r.queries.GetUser(ctx, uuid)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return userFromRow(row), nil
}

func userFromRow(row db.User) User {
	return User{
		ID: row.ID.String(), RegistrationNumber: row.RegistrationNumber,
		GitHubID: row.GithubID, GitHubLogin: row.GithubLogin,
		DisplayName: optionalText(row.DisplayName), AvatarURL: optionalText(row.AvatarUrl),
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time, LastLoginAt: row.LastLoginAt.Time,
	}
}

func nullableText(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func optionalText(s pgtype.Text) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}
