package projects

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const countTrendingCandidates = `SELECT count(*) FROM projects
WHERE NOT archived AND NOT disabled AND NOT is_fork AND visibility = 'public' AND synced_at IS NOT NULL
`

func (q *queries) CountTrendingCandidates(ctx context.Context) (int64, error) {
	row := q.db.WithContext(ctx).Raw(countTrendingCandidates).Row()
	var count int64
	err := row.Scan(&count)
	return count, err
}

const getTrendingProjectByGitHubID = `SELECT id, github_id, github_name, github_full_name, owner_login, owner_avatar_url, github_description, language, topics, license, stars, forks, subscribers_count, open_issues, default_branch, visibility, archived, disabled, is_fork, is_template, html_url, homepage, clone_url, ssh_url, github_created_at, github_updated_at, pushed_at, synced_at, sync_attempted_at, sync_failed, description FROM project_catalog WHERE github_id = (@p1)
`

func (q *queries) GetTrendingProjectByGitHubID(ctx context.Context, githubID pgtype.Int8) (projectCatalogRow, error) {
	var row projectCatalogRow
	result := q.db.WithContext(ctx).Raw(getTrendingProjectByGitHubID, sql.Named("p1", githubID)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const listStarSyncCandidates = `SELECT p.id, p.github_id, p.github_name, p.github_full_name, p.owner_login, p.owner_avatar_url, p.github_description, p.language, p.topics, p.license, p.stars, p.forks, p.subscribers_count, p.open_issues, p.default_branch, p.visibility, p.archived, p.disabled, p.is_fork, p.is_template, p.html_url, p.homepage, p.clone_url, p.ssh_url, p.github_created_at, p.github_updated_at, p.pushed_at, p.synced_at, p.sync_attempted_at, p.sync_failed, p.description
FROM project_catalog p
LEFT JOIN project_trending_stats s ON s.project_id = p.id
WHERE NOT p.archived AND NOT p.disabled AND NOT p.is_fork
    AND p.visibility = 'public' AND p.synced_at IS NOT NULL
    AND (s.sync_attempted_at IS NULL OR s.sync_attempted_at < (@p1)::timestamptz)
ORDER BY s.sync_attempted_at ASC NULLS FIRST, p.stars DESC NULLS LAST, p.id
`

func (q *queries) ListStarSyncCandidates(ctx context.Context, dueBefore pgtype.Timestamptz) ([]listStarSyncCandidatesRow, error) {
	var items []listStarSyncCandidatesRow
	result := q.db.WithContext(ctx).Raw(listStarSyncCandidates, sql.Named("p1", dueBefore)).Scan(&items)
	return items, result.Error
}

const listTrendingProjects = `SELECT p.id, p.github_id, p.github_name, p.github_full_name, p.owner_login, p.owner_avatar_url, p.github_description, p.language, p.topics, p.license, p.stars, p.forks, p.subscribers_count, p.open_issues, p.default_branch, p.visibility, p.archived, p.disabled, p.is_fork, p.is_template, p.html_url, p.homepage, p.clone_url, p.ssh_url, p.github_created_at, p.github_updated_at, p.pushed_at, p.synced_at, p.sync_attempted_at, p.sync_failed, p.description, s.project_id AS stats_project_id, s.stars_today AS stats_stars_today, s.stars_7d AS stats_stars_7d, s.stars_30d AS stats_stars_30d, s.calculated_at AS stats_calculated_at, s.sync_attempted_at AS stats_sync_attempted_at, s.sync_failed AS stats_sync_failed, h.week_start
FROM project_catalog p
JOIN project_trending_stats s ON s.project_id = p.id
JOIN LATERAL (
    SELECT week_start FROM project_star_history WHERE project_id = p.id ORDER BY week_start DESC LIMIT 1
) h ON true
WHERE NOT p.archived AND NOT p.disabled AND NOT p.is_fork
    AND p.visibility = 'public' AND p.synced_at IS NOT NULL
    AND s.calculated_at IS NOT NULL
ORDER BY p.id
`

func (q *queries) ListTrendingProjects(ctx context.Context) ([]listTrendingProjectsRow, error) {
	var items []listTrendingProjectsRow
	result := q.db.WithContext(ctx).Raw(listTrendingProjects).Scan(&items)
	return items, result.Error
}

func (q *queries) MarkStarSyncFailed(ctx context.Context, projectID string) error {
	return q.db.WithContext(ctx).Table("project_trending_stats").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"sync_attempted_at", "sync_failed"}),
	}).Create(map[string]any{"project_id": projectID, "sync_attempted_at": gorm.Expr("now()"), "sync_failed": true}).Error
}

func (q *queries) SaveStarWeek(ctx context.Context, arg saveStarWeekParams) error {
	return q.db.WithContext(ctx).Table("project_star_history").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "week_start"}},
		DoUpdates: clause.AssignmentColumns([]string{"weekly_total", "daily_counts", "fetched_at"}),
	}).Create(map[string]any{"project_id": arg.ProjectID, "week_start": arg.WeekStart, "weekly_total": arg.WeeklyTotal, "daily_counts": pq.Array(arg.DailyCounts), "fetched_at": arg.FetchedAt}).Error
}

func (q *queries) SaveTrendingStats(ctx context.Context, arg saveTrendingStatsParams) error {
	return q.db.WithContext(ctx).Table("project_trending_stats").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"stars_today", "stars_7d", "stars_30d", "calculated_at", "sync_attempted_at", "sync_failed"}),
	}).Create(map[string]any{
		"project_id": arg.ProjectID, "stars_today": arg.StarsToday, "stars_7d": arg.Stars7d, "stars_30d": arg.Stars30d,
		"calculated_at": arg.CalculatedAt, "sync_attempted_at": arg.CalculatedAt, "sync_failed": false,
	}).Error
}
