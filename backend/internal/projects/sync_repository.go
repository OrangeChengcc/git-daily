package projects

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

func (r *Repository) ListSyncCandidates(ctx context.Context, dueAt time.Time, batchSize int32) ([]db.ListProjectSyncCandidatesRow, error) {
	return r.queries.ListProjectSyncCandidates(ctx, db.ListProjectSyncCandidatesParams{DueAt: timestamp(dueAt), BatchSize: batchSize})
}

func (r *Repository) SaveChecked(ctx context.Context, id string, repo github.Repository, checkedAt, nextCheckAt time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	changed, err := saveCheckedMetadata(ctx, r.queries.WithTx(tx), id, repo, checkedAt, nextCheckAt)
	if err != nil {
		return false, err
	}
	return changed, tx.Commit(ctx)
}

func saveCheckedMetadata(ctx context.Context, queries *db.Queries, id string, repo github.Repository, checkedAt, nextCheckAt time.Time) (bool, error) {
	count, err := queries.SaveGitHubMetadata(ctx, githubMetadataParams(id, repo))
	if err != nil {
		return false, err
	}
	err = queries.CompleteProjectCheck(ctx, db.CompleteProjectCheckParams{ProjectID: id, CheckedAt: timestamp(checkedAt), NextCheckAt: timestamp(nextCheckAt)})
	return count > 0, err
}

func (r *Repository) RecordSyncFailure(ctx context.Context, id string, checkedAt, nextCheckAt time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	changed, err := queries.MarkSyncFailed(ctx, id)
	if err != nil {
		return false, err
	}
	if err := queries.FailProjectCheck(ctx, db.FailProjectCheckParams{ProjectID: id, CheckedAt: timestamp(checkedAt), NextCheckAt: timestamp(nextCheckAt)}); err != nil {
		return false, err
	}
	return changed > 0, tx.Commit(ctx)
}

func (r *Repository) SyncPausedUntil(ctx context.Context) (time.Time, error) {
	paused, err := r.queries.GetProjectSyncPause(ctx)
	return paused.Time, err
}
func (r *Repository) PauseSync(ctx context.Context, until time.Time) error {
	return r.queries.PauseProjectSync(ctx, timestamp(until))
}

// Only resolve the current GitHub path, never a reused historical stable ID.
func (r *Repository) ReusableProject(ctx context.Context, path string) (Project, error) {
	row, err := r.queries.GetReusableProjectByPath(ctx, db.GetReusableProjectByPathParams{Repository: path, DueAt: timestamp(time.Now())})
	return projectFromRow(row), err
}
