package projects

import (
	"context"
)

func (r *Repository) TryTrendingSyncLock(ctx context.Context) (func(), bool, error) {
	return r.trySyncLock(ctx, 714203503)
}

func (r *Repository) TrendingProject(ctx context.Context, id int64) (Project, error) {
	row, err := r.queries.GetTrendingProjectByGitHubID(ctx, number(id))
	return projectFromRow(row), err
}
