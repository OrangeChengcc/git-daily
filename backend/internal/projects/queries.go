package projects

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
)

type queries struct{ db *gorm.DB }

func newQueries(database *gorm.DB) *queries    { return &queries{db: database} }
func (q *queries) WithTx(tx *gorm.DB) *queries { return newQueries(tx) }

func rowError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return sql.ErrNoRows
	}
	return err
}

func (q *queries) CompleteProjectCheck(ctx context.Context, arg completeProjectCheckParams) error {
	return q.db.WithContext(ctx).Model(&projectSyncStateRow{}).Where("project_id = ?", arg.ProjectID).Updates(map[string]any{
		"last_checked_at": arg.CheckedAt, "last_attempted_at": arg.CheckedAt, "next_check_at": arg.NextCheckAt, "failure_count": 0,
	}).Error
}

func (q *queries) FailProjectCheck(ctx context.Context, arg failProjectCheckParams) error {
	return q.db.WithContext(ctx).Model(&projectSyncStateRow{}).Where("project_id = ?", arg.ProjectID).Updates(map[string]any{
		"last_attempted_at": arg.CheckedAt, "next_check_at": arg.NextCheckAt, "failure_count": gorm.Expr("failure_count + 1"),
	}).Error
}

const findProjectForImport = `SELECT id, github_id FROM projects
WHERE github_id = (@p1)::bigint OR lower(id) = lower((@p2)::text)
ORDER BY (github_id = (@p1)::bigint) DESC NULLS LAST
LIMIT 1 FOR UPDATE
`

func (q *queries) FindProjectForImport(ctx context.Context, arg findProjectForImportParams) (findProjectForImportRow, error) {
	var row findProjectForImportRow
	result := q.db.WithContext(ctx).Raw(findProjectForImport, sql.Named("p1", arg.GithubID), sql.Named("p2", arg.RepositoryPath)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const getProjectByPath = `SELECT id, github_id, github_name, github_full_name, owner_login, owner_avatar_url, github_description, language, topics, license, stars, forks, subscribers_count, open_issues, default_branch, visibility, archived, disabled, is_fork, is_template, html_url, homepage, clone_url, ssh_url, github_created_at, github_updated_at, pushed_at, synced_at, sync_attempted_at, sync_failed, description FROM project_catalog
WHERE lower(id) = lower((@p1)::text) OR lower(github_full_name) = lower((@p1)::text)
ORDER BY (lower(id) = lower((@p1)::text)) DESC, id
LIMIT 1
`

func (q *queries) GetProjectByPath(ctx context.Context, dollar_1 string) (projectCatalogRow, error) {
	var row projectCatalogRow
	result := q.db.WithContext(ctx).Raw(getProjectByPath, sql.Named("p1", dollar_1)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const getProjectSyncPause = `SELECT paused_until FROM github_api_sync_control WHERE singleton=true
`

func (q *queries) GetProjectSyncPause(ctx context.Context) (pgtype.Timestamptz, error) {
	row := q.db.WithContext(ctx).Raw(getProjectSyncPause).Row()
	var paused_until pgtype.Timestamptz
	err := row.Scan(&paused_until)
	return paused_until, err
}

const getReusableProjectByPath = `SELECT p.id, p.github_id, p.github_name, p.github_full_name, p.owner_login, p.owner_avatar_url, p.github_description, p.language, p.topics, p.license, p.stars, p.forks, p.subscribers_count, p.open_issues, p.default_branch, p.visibility, p.archived, p.disabled, p.is_fork, p.is_template, p.html_url, p.homepage, p.clone_url, p.ssh_url, p.github_created_at, p.github_updated_at, p.pushed_at, p.synced_at, p.sync_attempted_at, p.sync_failed, p.description FROM project_catalog p JOIN project_sync_state s ON s.project_id=p.id
WHERE lower(COALESCE(NULLIF(p.github_full_name,''),p.id))=lower((@p1)::text)
 AND p.synced_at IS NOT NULL AND p.stars IS NOT NULL AND s.next_check_at > (@p2)::timestamptz
LIMIT 1
`

func (q *queries) GetReusableProjectByPath(ctx context.Context, arg getReusableProjectByPathParams) (projectCatalogRow, error) {
	var row projectCatalogRow
	result := q.db.WithContext(ctx).Raw(getReusableProjectByPath, sql.Named("p1", arg.Repository), sql.Named("p2", arg.DueAt)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

func (q *queries) InsertImportedProject(ctx context.Context, arg insertImportedProjectParams) error {
	return q.db.WithContext(ctx).Table("projects").Create(map[string]any{"id": arg.ID, "github_id": arg.GithubID, "github_name": arg.GithubName}).Error
}

const listProjectSyncCandidates = `SELECT p.id,p.github_id,COALESCE(NULLIF(p.github_full_name,''),p.id) AS repository,s.failure_count
FROM project_sync_state s JOIN projects p ON p.id=s.project_id
WHERE s.next_check_at <= (@p1)::timestamptz
ORDER BY (s.last_checked_at IS NULL AND s.failure_count=0) DESC,s.next_check_at,s.project_id
LIMIT (@p2)
`

func (q *queries) ListProjectSyncCandidates(ctx context.Context, arg listProjectSyncCandidatesParams) ([]listProjectSyncCandidatesRow, error) {
	var items []listProjectSyncCandidatesRow
	result := q.db.WithContext(ctx).Raw(listProjectSyncCandidates, sql.Named("p1", arg.DueAt), sql.Named("p2", arg.BatchSize)).Scan(&items)
	return items, result.Error
}

func (q *queries) ListProjects(ctx context.Context) ([]projectCatalogRow, error) {
	var rows []projectCatalogRow
	err := q.db.WithContext(ctx).Order("stars DESC NULLS LAST").Order("id ASC").Find(&rows).Error
	return rows, err
}

func (q *queries) MarkSyncFailed(ctx context.Context, id string) (int64, error) {
	result := q.db.WithContext(ctx).Model(&projectRow{}).Where("id = ? AND NOT sync_failed", id).
		Updates(map[string]any{"sync_failed": true, "sync_attempted_at": gorm.Expr("now()")})
	return result.RowsAffected, result.Error
}

const pauseProjectSync = `WITH paused AS (
 UPDATE github_api_sync_control SET paused_until=GREATEST(paused_until,(@p1)::timestamptz)
 WHERE singleton=true RETURNING paused_until
)
UPDATE readme_sync_control SET paused_until=paused.paused_until FROM paused WHERE singleton=true
`

func (q *queries) PauseProjectSync(ctx context.Context, pausedUntil pgtype.Timestamptz) error {
	return q.db.WithContext(ctx).Exec(pauseProjectSync, sql.Named("p1", pausedUntil)).Error
}

const saveGitHubMetadata = `UPDATE projects SET
    github_id = (@p1), github_description = (@p2), language = (@p3),
    stars = (@p4), forks = (@p5), github_created_at = (@p6),
    github_updated_at = (@p7), pushed_at = (@p8), open_issues = (@p9),
    default_branch = (@p10), topics = (@p11), homepage = (@p12), archived = (@p13),
    github_name = (@p14), github_full_name = (@p15), html_url = (@p16),
    subscribers_count = COALESCE((@p17)::bigint, subscribers_count), disabled = (@p18), visibility = (@p19),
    is_fork = (@p20), is_template = (@p21), clone_url = (@p22), ssh_url = (@p23),
    owner_login = (@p24), owner_avatar_url = (@p25), license = (@p26),
    synced_at = now(), sync_attempted_at = now(), sync_failed = false
WHERE id = (@p27)
AND (synced_at IS NULL OR sync_failed OR ROW(github_id, github_description, language, stars, forks, github_created_at, github_updated_at, pushed_at, open_issues, default_branch, topics, homepage, archived, github_name, github_full_name, html_url, subscribers_count, disabled, visibility, is_fork, is_template, clone_url, ssh_url, owner_login, owner_avatar_url, license)
 IS DISTINCT FROM ROW((@p1), (@p2), (@p3), (@p4), (@p5), (@p6), (@p7), (@p8), (@p9), (@p10), (@p11), (@p12), (@p13), (@p14), (@p15), (@p16), COALESCE((@p17)::bigint, subscribers_count), (@p18), (@p19), (@p20), (@p21), (@p22), (@p23), (@p24), (@p25), (@p26)))
`

func (q *queries) SaveGitHubMetadata(ctx context.Context, arg saveGitHubMetadataParams) (int64, error) {
	result := q.db.WithContext(ctx).Exec(saveGitHubMetadata, sql.Named("p1", arg.GithubID), sql.Named("p2", arg.GithubDescription), sql.Named("p3", arg.Language), sql.Named("p4", arg.Stars), sql.Named("p5", arg.Forks), sql.Named("p6", arg.GithubCreatedAt), sql.Named("p7", arg.GithubUpdatedAt), sql.Named("p8", arg.PushedAt), sql.Named("p9", arg.OpenIssues), sql.Named("p10", arg.DefaultBranch), sql.Named("p11", arg.Topics), sql.Named("p12", arg.Homepage), sql.Named("p13", arg.Archived), sql.Named("p14", arg.GithubName), sql.Named("p15", arg.GithubFullName), sql.Named("p16", arg.HtmlUrl), sql.Named("p17", arg.SubscribersCount), sql.Named("p18", arg.Disabled), sql.Named("p19", arg.Visibility), sql.Named("p20", arg.IsFork), sql.Named("p21", arg.IsTemplate), sql.Named("p22", arg.CloneUrl), sql.Named("p23", arg.SshUrl), sql.Named("p24", arg.OwnerLogin), sql.Named("p25", arg.OwnerAvatarUrl), sql.Named("p26", arg.License), sql.Named("p27", arg.ID))
	return result.RowsAffected, result.Error
}
