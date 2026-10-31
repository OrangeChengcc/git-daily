package projects

import (
	"context"
	"errors"
	"fmt"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) EnsureImportCategory(ctx context.Context, category string) error {
	return r.queries.EnsureImportCategory(ctx, category)
}

// ImportRepository atomically inserts or refreshes full metadata, preserving an
// existing project's stable ID, category and Chinese introduction.
// Callers hold TrySyncLock for the entire import, including concurrent workers.
func (r *Repository) ImportRepository(ctx context.Context, repo github.Repository, category string) (bool, error) {
	if repo.ID <= 0 || repo.Name == "" || repo.FullName == "" || repo.Stars == nil || repo.Forks == nil || repo.SubscribersCount == nil {
		return false, fmt.Errorf("full repository metadata is required for import")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	queries := db.New(tx)
	existing, err := queries.FindProjectForImport(ctx, db.FindProjectForImportParams{GithubID: repo.ID, RepositoryPath: repo.FullName})
	inserted := errors.Is(err, pgx.ErrNoRows)
	id := repo.FullName
	if inserted {
		err = queries.InsertImportedProject(ctx, db.InsertImportedProjectParams{ID: id, GithubID: number(repo.ID), GithubName: text(&repo.Name), Category: category})
	} else if err == nil {
		if existing.GithubID.Valid && existing.GithubID.Int64 != repo.ID {
			return false, fmt.Errorf("repository path belongs to a different GitHub ID")
		}
		id = existing.ID
	}
	if err != nil {
		return false, err
	}
	if err := queries.SaveGitHubMetadata(ctx, githubMetadataParams(id, repo)); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return inserted, nil
}
