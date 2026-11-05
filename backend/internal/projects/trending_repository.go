package projects

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

func (r *Repository) ListStarSyncCandidates(ctx context.Context, dueBefore time.Time) ([]StarSyncCandidate, error) {
	rows, err := r.queries.ListStarSyncCandidates(ctx, timestamp(dueBefore))
	if err != nil {
		return nil, err
	}
	projects := make([]StarSyncCandidate, 0, len(rows))
	for _, row := range rows {
		project := row.ProjectCatalog
		path := project.ID
		if project.GithubFullName.Valid && project.GithubFullName.String != "" {
			path = project.GithubFullName.String
		}
		projects = append(projects, StarSyncCandidate{ID: project.ID, Repository: path, CreatedAt: project.GithubCreatedAt.Time})
	}
	return projects, nil
}

func (r *Repository) SaveStarHistory(ctx context.Context, id string, history []github.StarWeek, totals StarTotals, fetchedAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	for _, week := range history {
		if err := queries.SaveStarWeek(ctx, db.SaveStarWeekParams{ProjectID: id, WeekStart: week.Week, WeeklyTotal: week.Total, DailyCounts: week.Days, FetchedAt: timestamp(fetchedAt)}); err != nil {
			return err
		}
	}
	params := db.SaveTrendingStatsParams{ProjectID: id, CalculatedAt: timestamp(fetchedAt)}
	if totals.Today != nil {
		params.StarsToday = number(*totals.Today)
	}
	if totals.Days7 != nil {
		params.Stars7d = number(*totals.Days7)
	}
	if totals.Days30 != nil {
		params.Stars30d = number(*totals.Days30)
	}
	if err := queries.SaveTrendingStats(ctx, params); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) MarkStarSyncFailed(ctx context.Context, id string) error {
	return r.queries.MarkStarSyncFailed(ctx, id)
}

func (r *Repository) ListTrendingProjects(ctx context.Context) ([]db.ListTrendingProjectsRow, error) {
	return r.queries.ListTrendingProjects(ctx)
}

func (r *Repository) CountTrendingCandidates(ctx context.Context) (int64, error) {
	return r.queries.CountTrendingCandidates(ctx)
}

func (r *Repository) TryStarSyncLock(ctx context.Context) (func(), bool, error) {
	return r.trySyncLock(ctx, 714203502)
}

func (r *Repository) TryTrendingSyncLock(ctx context.Context) (func(), bool, error) {
	return r.trySyncLock(ctx, 714203503)
}

func (r *Repository) TrendingProject(ctx context.Context, id int64) (Project, error) {
	row, err := r.queries.GetTrendingProjectByGitHubID(ctx, number(id))
	return projectFromRow(row), err
}
