package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"gitdaily/api/internal/github"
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
	if repo.ID <= 0 || repo.Name == "" || repo.FullName == "" || repo.Stars == nil || repo.Forks == nil || repo.SubscribersCount == nil {
		return false, false, fmt.Errorf("full repository metadata is required for import")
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
	id := repo.FullName
	if inserted && repo.Visibility != "public" {
		return false, false, fmt.Errorf("only public repositories can be imported")
	}
	if inserted {
		err = queries.InsertImportedProject(ctx, insertImportedProjectParams{ID: id, GithubID: number(repo.ID), GithubName: text(&repo.Name)})
	} else if err == nil {
		if existing.GithubID.Valid && existing.GithubID.Int64 != repo.ID {
			return false, false, fmt.Errorf("repository path belongs to a different GitHub ID")
		}
		id = existing.ID
	}
	if err != nil {
		return false, false, err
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
