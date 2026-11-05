package projects

import (
	"context"
	"errors"
	"fmt"
	"time"

	db "gitdaily/api/internal/platform/postgres/sqlc"

	"github.com/jackc/pgx/v5"
)

func (r *Repository) LatestTop100Snapshot(ctx context.Context) (Top100Snapshot, error) {
	v, err := r.queries.LatestTop100Snapshot(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Top100Snapshot{}, ErrNotFound
	}
	return Top100Snapshot{ID: v.ID, ProjectCount: int(v.ProjectCount), FetchedAt: v.FetchedAt.Time}, err
}

func (r *Repository) ExistingTop100GitHubIDs(ctx context.Context, ids []int64) (map[int64]bool, error) {
	rows, err := r.queries.ExistingTop100GitHubIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	existing := make(map[int64]bool, len(rows))
	for _, id := range rows {
		existing[id.Int64] = true
	}
	return existing, nil
}

func (r *Repository) ListTop100Entries(ctx context.Context, snapshotID int64, page int) ([]Top100Project, bool, error) {
	rows, err := r.queries.ListTop100Entries(ctx, db.ListTop100EntriesParams{SnapshotID: snapshotID, Offset: int32((page - 1) * top100PageSize)})
	if err != nil {
		return nil, false, err
	}
	projects := make([]Top100Project, 0, len(rows))
	unavailable := false
	for _, row := range rows {
		project := projectFromRow(row.ProjectCatalog)
		projects = append(projects, Top100Project{Project: project, Rank: int(row.Rank)})
		unavailable = unavailable || row.ProjectCatalog.SyncFailed || !project.DataAvailable
	}
	return projects, unavailable, nil
}

// Metadata is kept in projects; the transaction publishes only a complete ranking.
// GitHub IDs resolve renamed repositories to their existing stable application IDs.
func (r *Repository) PublishTop100(ctx context.Context, githubIDs []int64, fetchedAt time.Time) error {
	if len(githubIDs) != top100Limit {
		return fmt.Errorf("Top100 requires exactly %d projects", top100Limit)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	id, err := queries.CreateTop100Snapshot(ctx, db.CreateTop100SnapshotParams{
		Source: top100Source, ProjectCount: top100Limit, FetchedAt: timestamp(fetchedAt),
	})
	if err != nil {
		return err
	}
	for index, githubID := range githubIDs {
		_, err := queries.InsertTop100Entry(ctx, db.InsertTop100EntryParams{SnapshotID: id, Rank: int16(index + 1), GithubID: number(githubID)})
		if err != nil {
			return fmt.Errorf("save Top100 rank %d: %w", index+1, err)
		}
	}
	affected, err := queries.PublishTop100Snapshot(ctx, id)
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("Top100 ranking is incomplete")
	}
	return tx.Commit(ctx)
}

func (r *Repository) TryTop100SyncLock(ctx context.Context) (func(), bool, error) {
	return r.trySyncLock(ctx, 714203504)
}
