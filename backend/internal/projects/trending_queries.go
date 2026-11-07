package projects

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5/pgtype"
)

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
