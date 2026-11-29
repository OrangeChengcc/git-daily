package postgres

import (
	"context"
	"database/sql"
	"errors"
	"gitdaily/api/internal/contracts/github"
	projecttasksdb "gitdaily/api/internal/process/projecttasks/adapters/postgres"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"

	application "gitdaily/api/internal/contexts/catalog/projects/application"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func (r *Repository) Release(ctx context.Context, claims []projecttasksapp.Claim) error {
	return projecttasksdb.NewRepository(r.database).Release(ctx, claims)
}

func (r *Repository) ListSyncCandidates(ctx context.Context, due time.Time, size int32) ([]application.SyncCandidate, error) {
	claims, err := projecttasksdb.NewRepository(r.database).Claim(ctx, projecttasksapp.Metadata, due, size, false)
	if err != nil {
		return nil, err
	}
	return r.loadSyncCandidates(ctx, claims)
}

func (r *Repository) ClaimSyncProject(ctx context.Context, id string, due time.Time) ([]application.SyncCandidate, error) {
	claims, err := projecttasksdb.NewRepository(r.database).ClaimProject(ctx, projecttasksapp.Metadata, due, id)
	if err != nil || len(claims) == 0 {
		return nil, err
	}
	return r.loadSyncCandidates(ctx, claims)
}

func (r *Repository) loadSyncCandidates(ctx context.Context, claims []projecttasksapp.Claim) ([]application.SyncCandidate, error) {
	items := make([]application.SyncCandidate, 0, len(claims))
	var rows []syncProjectRow
	if err := r.database.WithContext(ctx).Table("projects").Select("id", "github_id", "github_full_name").Where("id IN ?", claimIDs(claims)).Find(&rows).Error; err != nil {
		return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, err)
	}
	byID := make(map[string]syncProjectRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	for _, c := range claims {
		row, ok := byID[c.ProjectID]
		if !ok {
			return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, sql.ErrNoRows)
		}
		path := c.ProjectID
		if row.GithubFullName.Valid && row.GithubFullName.String != "" {
			path = row.GithubFullName.String
		}
		items = append(items, application.SyncCandidate{Claim: c, ID: c.ProjectID, GitHubID: row.GithubID.Int64, Repository: path, FailureCount: c.FailureCount})
	}
	return items, nil
}

type syncProjectRow struct {
	ID             string
	GithubID       pgtype.Int8
	GithubFullName pgtype.Text
}

func claimIDs(claims []projecttasksapp.Claim) []string {
	ids := make([]string, len(claims))
	for i, c := range claims {
		ids[i] = c.ProjectID
	}
	return ids
}

func (r *Repository) SaveClaimed(ctx context.Context, c application.SyncCandidate, repo github.Repository, checked, next time.Time) (bool, error) {
	tx := r.database.WithContext(ctx).Begin()
	if tx.Error != nil {
		return false, tx.Error
	}
	defer tx.Rollback()
	tasks := projecttasksdb.NewRepository(tx)
	owned, err := tasks.Lock(ctx, c.Claim)
	if err != nil || !owned {
		return false, err
	}
	count, err := r.queries.WithTx(tx).SaveGitHubMetadata(ctx, githubMetadataParams(c.ID, repo))
	if err != nil {
		return false, err
	}
	if err := tasks.Complete(ctx, c.Claim, projecttasksapp.Completion{CheckedAt: checked, Result: "ready", NextRunAt: &next}); err != nil {
		return false, err
	}
	return count > 0, tx.Commit().Error
}

func (r *Repository) FailClaimed(ctx context.Context, c application.SyncCandidate, checked, next time.Time, reason string) (bool, error) {
	tx := r.database.WithContext(ctx).Begin()
	if tx.Error != nil {
		return false, tx.Error
	}
	defer tx.Rollback()
	tasks := projecttasksdb.NewRepository(tx)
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
	err = projecttasksdb.NewRepository(queries.db).CompleteExternal(ctx, id, projecttasksapp.Metadata, checkedAt, nextCheckAt)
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
func (r *Repository) ReusableProject(ctx context.Context, path string) (application.Project, error) {
	row, err := r.queries.GetReusableProjectByPath(ctx, getReusableProjectByPathParams{Repository: path, DueAt: timestamp(time.Now())})
	if errors.Is(err, sql.ErrNoRows) {
		return application.Project{}, application.ErrNotFound
	}
	return projectFromRow(row), err
}
