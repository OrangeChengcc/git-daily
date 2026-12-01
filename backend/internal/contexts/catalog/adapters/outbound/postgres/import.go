package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gitdaily/api/internal/contexts/catalog/application/usecases/importproject"
	"gitdaily/api/internal/contracts/github"
)

func (r *Repository) Import(ctx context.Context, repo github.Repository, resolve func(importproject.Existing) (string, error)) (importproject.Result, error) {
	tx := r.database.WithContext(ctx).Begin()
	if tx.Error != nil {
		return importproject.Result{}, tx.Error
	}
	defer tx.Rollback()
	queries := newQueries(tx)
	existing, err := queries.FindProjectForImport(ctx, findProjectForImportParams{GithubID: repo.ID, RepositoryPath: repo.FullName})
	inserted := errors.Is(err, sql.ErrNoRows)
	if err != nil && !inserted {
		return importproject.Result{}, err
	}
	var current importproject.Existing
	if !inserted {
		current = importproject.Existing{ID: existing.ID, GitHubID: intPointer(existing.GithubID)}
	}
	id, err := resolve(current)
	if err != nil {
		return importproject.Result{}, err
	}
	if inserted {
		if err := queries.InsertImportedProject(ctx, insertImportedProjectParams{ID: id, GithubID: number(repo.ID), GithubName: text(&repo.Name)}); err != nil {
			return importproject.Result{}, err
		}
	}
	now := time.Now()
	changed, err := saveCheckedMetadata(ctx, queries, id, repo, now, now.Add(r.checkInterval))
	if err != nil {
		return importproject.Result{}, err
	}
	if err := tx.Commit().Error; err != nil {
		return importproject.Result{}, err
	}
	return importproject.Result{ID: id, Inserted: inserted, Changed: changed}, nil
}
