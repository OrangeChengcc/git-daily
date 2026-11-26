package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gitdaily/api/internal/contexts/catalog/projects/domain"
	"gitdaily/api/internal/contracts/github"
)

// ImportRepository atomically inserts or refreshes full metadata, preserving an
// existing project's stable ID and Chinese introduction.
// Callers hold TrySyncLock for the entire import, including concurrent workers.
func (r *Repository) ImportRepository(ctx context.Context, repo github.Repository) (bool, error) {
	inserted, _, err := r.importRepository(ctx, repo)
	return inserted, err
}

func (r *Repository) ImportRepositoryIfChanged(ctx context.Context, repo github.Repository) (bool, error) {
	_, changed, err := r.importRepository(ctx, repo)
	return changed, err
}

func (r *Repository) importRepository(ctx context.Context, repo github.Repository) (bool, bool, error) {
	candidate := domain.ImportCandidate{
		GitHubID: repo.ID, Name: repo.Name, FullName: repo.FullName, Visibility: repo.Visibility,
		Stars: repo.Stars, Forks: repo.Forks, Subscribers: repo.SubscribersCount,
	}
	if err := candidate.ValidateMetadata(); err != nil {
		return false, false, err
	}
	tx := r.database.WithContext(ctx).Begin()
	err := tx.Error
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	queries := newQueries(tx)
	existing, err := queries.FindProjectForImport(ctx, findProjectForImportParams{GithubID: repo.ID, RepositoryPath: repo.FullName})
	inserted := errors.Is(err, sql.ErrNoRows)
	if err != nil && !inserted {
		return false, false, err
	}
	id, err := candidate.ResolveID(existing.ID, intPointer(existing.GithubID))
	if err != nil {
		return false, false, err
	}
	if inserted {
		if err := queries.InsertImportedProject(ctx, insertImportedProjectParams{ID: id, GithubID: number(repo.ID), GithubName: text(&repo.Name)}); err != nil {
			return false, false, err
		}
	}
	now := time.Now()
	changed, err := saveCheckedMetadata(ctx, queries, id, repo, now, now.Add(r.checkInterval))
	if err != nil {
		return false, false, err
	}
	if err := tx.Commit().Error; err != nil {
		return false, false, err
	}
	return inserted, changed, nil
}
