package projects

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projecttasks"
)

func (r *Repository) Release(ctx context.Context, claims []projecttasks.Claim) error {
	return projecttasks.NewRepository(r.database).Release(ctx, claims)
}

func (r *Repository) ListSyncCandidates(ctx context.Context, due time.Time, size int32) ([]SyncCandidate, error) {
	claims, err := projecttasks.NewRepository(r.database).Claim(ctx, projecttasks.Metadata, due, size, false)
	if err != nil {
		return nil, err
	}
	items := make([]SyncCandidate, 0, len(claims))
	for _, c := range claims {
		var row projectRow
		if err := r.database.WithContext(ctx).Where("id=?", c.ProjectID).Take(&row).Error; err != nil {
			return nil, projecttasks.ReleaseAfterError(ctx, r, claims, err)
		}
		path := c.ProjectID
		if row.GithubFullName.Valid && row.GithubFullName.String != "" {
			path = row.GithubFullName.String
		}
		items = append(items, SyncCandidate{Claim: c, ID: c.ProjectID, GitHubID: row.GithubID.Int64, Repository: path, FailureCount: c.FailureCount})
	}
	return items, nil
}

func (r *Repository) SaveClaimed(ctx context.Context, c SyncCandidate, repo github.Repository, checked, next time.Time) (bool, error) {
	tx := r.database.WithContext(ctx).Begin()
	if tx.Error != nil {
		return false, tx.Error
	}
	defer tx.Rollback()
	tasks := projecttasks.NewRepository(tx)
	owned, err := tasks.Lock(ctx, c.Claim)
	if err != nil || !owned {
		return false, err
	}
	count, err := r.queries.WithTx(tx).SaveGitHubMetadata(ctx, githubMetadataParams(c.ID, repo))
	if err != nil {
		return false, err
	}
	if err := tasks.Complete(ctx, c.Claim, projecttasks.Completion{CheckedAt: checked, Result: "ready", NextRunAt: &next}); err != nil {
		return false, err
	}
	return count > 0, tx.Commit().Error
}

func (r *Repository) FailClaimed(ctx context.Context, c SyncCandidate, checked, next time.Time, reason string) (bool, error) {
	tx := r.database.WithContext(ctx).Begin()
	if tx.Error != nil {
		return false, tx.Error
	}
	defer tx.Rollback()
	tasks := projecttasks.NewRepository(tx)
	owned, err := tasks.Lock(ctx, c.Claim)
	if err != nil || !owned {
		return false, err
	}
	count, err := r.queries.WithTx(tx).MarkSyncFailed(ctx, c.ID)
	if err != nil {
		return false, err
	}
	if err := tasks.Fail(ctx, c.Claim, next, reason); err != nil {
		return false, err
	}
	return count > 0, tx.Commit().Error
}

func (r *Repository) SaveChecked(ctx context.Context, id string, repo github.Repository, checkedAt, nextCheckAt time.Time) (bool, error) {
	tx := r.database.WithContext(ctx).Begin()
	err := tx.Error
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	changed, err := saveCheckedMetadata(ctx, r.queries.WithTx(tx), id, repo, checkedAt, nextCheckAt)
	if err != nil {
		return false, err
	}
	return changed, tx.Commit().Error
}

func saveCheckedMetadata(ctx context.Context, queries *queries, id string, repo github.Repository, checkedAt, nextCheckAt time.Time) (bool, error) {
	count, err := queries.SaveGitHubMetadata(ctx, githubMetadataParams(id, repo))
	if err != nil {
		return false, err
	}
	err = projecttasks.NewRepository(queries.db).CompleteExternal(ctx, id, projecttasks.Metadata, checkedAt, nextCheckAt)
	return count > 0, err
}

func (r *Repository) RecordSyncFailure(ctx context.Context, id string, checkedAt, nextCheckAt time.Time) (bool, error) {
	tx := r.database.WithContext(ctx).Begin()
	err := tx.Error
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	queries := r.queries.WithTx(tx)
	changed, err := queries.MarkSyncFailed(ctx, id)
	if err != nil {
		return false, err
	}
	if err := tx.Exec("UPDATE project_tasks SET status='failed',failure_count=failure_count+1,last_attempted_at=?,next_run_at=?,last_error='metadata synchronization failed',updated_at=now() WHERE project_id=? AND task_type='metadata'", checkedAt, nextCheckAt, id).Error; err != nil {
		return false, err
	}
	return changed > 0, tx.Commit().Error
}

// Only resolve the current GitHub path, never a reused historical stable ID.
func (r *Repository) ReusableProject(ctx context.Context, path string) (Project, error) {
	row, err := r.queries.GetReusableProjectByPath(ctx, getReusableProjectByPathParams{Repository: path, DueAt: timestamp(time.Now())})
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return projectFromRow(row), err
}
