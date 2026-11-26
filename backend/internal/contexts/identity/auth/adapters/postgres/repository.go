package postgres

import (
	"context"
	"database/sql"
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
)

type Repository struct {
	database *gorm.DB
	queries  *queries
}

func NewRepository(database *gorm.DB) *Repository {
	return &Repository{database: database, queries: newQueries(database)}
}

func (r *Repository) Upsert(ctx context.Context, p application.Profile) (application.User, error) {
	params := updateGitHubUserParams{
		GithubID: p.ID, GithubLogin: p.Login, DisplayName: nullableText(p.Name), AvatarUrl: nullableText(p.AvatarURL),
	}
	row, err := r.queries.UpdateGitHubUser(ctx, params)
	if err == nil {
		return userFromRow(row), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return application.User{}, err
	}
	// Serialize new registrations with a dedicated transaction lock. The second lookup handles
	// simultaneous first logins for the same GitHub account without consuming an ordinal.
	tx := r.database.WithContext(ctx).Begin()
	err = tx.Error
	if err != nil {
		return application.User{}, err
	}
	defer tx.Rollback()
	queries := r.queries.WithTx(tx)
	if err := queries.LockRegistrations(ctx); err != nil {
		return application.User{}, err
	}
	row, err = queries.UpdateGitHubUser(ctx, params)
	if errors.Is(err, sql.ErrNoRows) {
		number, err := queries.NextRegistrationNumber(ctx)
		if err != nil {
			return application.User{}, err
		}
		row, err = queries.CreateGitHubUser(ctx, createGitHubUserParams{
			GithubID: p.ID, GithubLogin: p.Login, DisplayName: nullableText(p.Name), AvatarUrl: nullableText(p.AvatarURL), RegistrationNumber: number,
		})
		if err != nil {
			return application.User{}, err
		}
		if err := queries.RecordSiteRegistration(ctx); err != nil {
			return application.User{}, err
		}
	} else if err != nil {
		return application.User{}, err
	}
	if err := tx.Commit().Error; err != nil {
		return application.User{}, err
	}
	return userFromRow(row), nil
}

func (r *Repository) Get(ctx context.Context, id string) (application.User, error) {
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil {
		return application.User{}, application.ErrNotFound
	}
	row, err := r.queries.GetUser(ctx, uuid)
	if errors.Is(err, sql.ErrNoRows) {
		return application.User{}, application.ErrNotFound
	}
	if err != nil {
		return application.User{}, err
	}
	return userFromRow(row), nil
}

func userFromRow(row userRow) application.User {
	return application.User{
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
