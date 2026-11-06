package readme

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

func (q *queries) CompleteReadmeCheck(ctx context.Context, arg completeReadmeCheckParams) error {
	return q.db.WithContext(ctx).Model(&projectReadmeSyncStateRow{}).Where("project_id = ?", arg.ProjectID).Updates(map[string]any{
		"status": arg.Status, "last_checked_at": arg.CheckedAt, "next_check_at": arg.NextCheckAt, "failure_count": 0,
	}).Error
}

func (q *queries) DeleteProjectReadmeMedia(ctx context.Context, projectID string) error {
	return q.db.WithContext(ctx).Where("project_id = ?", projectID).Delete(&projectReadmeMediumRow{}).Error
}

func (q *queries) FailReadmeCheck(ctx context.Context, arg failReadmeCheckParams) error {
	return q.db.WithContext(ctx).Model(&projectReadmeSyncStateRow{}).Where("project_id = ?", arg.ProjectID).Updates(map[string]any{
		"status": gorm.Expr("CASE WHEN status = 'missing' THEN status ELSE 'failed' END"), "failure_count": gorm.Expr("failure_count + 1"), "next_check_at": arg.NextCheckAt,
	}).Error
}

func (q *queries) GetProjectReadme(ctx context.Context, projectID string) (projectReadmeRow, error) {
	var row projectReadmeRow
	err := q.db.WithContext(ctx).Where("project_id = ?", projectID).Take(&row).Error
	return row, rowError(err)
}

const getProjectReadmeDetail = `SELECT r.source_url, r.commit_sha, r.content_hash, r.content, r.fetched_at,
       rendered.html, rendered.rendered_at
FROM project_readmes r
LEFT JOIN project_readme_renders rendered
    ON rendered.project_id = r.project_id AND rendered.readme_hash = r.content_hash
    AND rendered.source_url = r.source_url AND rendered.renderer_version = (@p1)
WHERE r.project_id = (@p2)
AND NOT EXISTS (SELECT 1 FROM project_readme_sync_state s WHERE s.project_id = r.project_id AND s.status = 'missing')
`

func (q *queries) GetProjectReadmeDetail(ctx context.Context, arg getProjectReadmeDetailParams) (getProjectReadmeDetailRow, error) {
	var row getProjectReadmeDetailRow
	result := q.db.WithContext(ctx).Raw(getProjectReadmeDetail, sql.Named("p1", arg.RendererVersion), sql.Named("p2", arg.ProjectID)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const getReadmeSyncPause = `SELECT paused_until FROM github_api_sync_control WHERE singleton = true
`

func (q *queries) GetReadmeSyncPause(ctx context.Context) (pgtype.Timestamptz, error) {
	row := q.db.WithContext(ctx).Raw(getReadmeSyncPause).Row()
	var paused_until pgtype.Timestamptz
	err := row.Scan(&paused_until)
	return paused_until, err
}

func (q *queries) GetReadmeSyncState(ctx context.Context, projectID string) (projectReadmeSyncStateRow, error) {
	var row projectReadmeSyncStateRow
	err := q.db.WithContext(ctx).Where("project_id = ?", projectID).Take(&row).Error
	return row, rowError(err)
}

func (q *queries) InsertProjectReadmeMedia(ctx context.Context, arg insertProjectReadmeMediaParams) error {
	row := projectReadmeMediumRow{ProjectID: arg.ProjectID, ReadmeHash: arg.ReadmeHash, Position: arg.Position, Kind: arg.Kind, Url: arg.Url, AltText: arg.AltText, Title: arg.Title, Recommended: arg.Recommended}
	return q.db.WithContext(ctx).Create(&row).Error
}

const listCurrentProjectReadmeMedia = `SELECT m.position, m.kind, m.url, m.alt_text, m.title, m.recommended
FROM project_readme_media m
JOIN project_readmes r ON r.project_id = m.project_id AND r.content_hash = m.readme_hash
WHERE m.project_id = (@p1)
AND NOT EXISTS (SELECT 1 FROM project_readme_sync_state s WHERE s.project_id = m.project_id AND s.status = 'missing')
ORDER BY m.position
`

func (q *queries) ListCurrentProjectReadmeMedia(ctx context.Context, projectID string) ([]listCurrentProjectReadmeMediaRow, error) {
	var items []listCurrentProjectReadmeMediaRow
	result := q.db.WithContext(ctx).Raw(listCurrentProjectReadmeMedia, sql.Named("p1", projectID)).Scan(&items)
	return items, result.Error
}

const listReadmeCandidates = `SELECT p.id, COALESCE(NULLIF(p.github_full_name, ''), p.id) AS repository,
       s.failure_count
FROM project_readme_sync_state s
JOIN projects p ON p.id = s.project_id
WHERE s.next_check_at <= (@p1)::timestamptz
  AND (NOT (@p2)::boolean OR (s.last_checked_at IS NULL AND s.failure_count = 0))
ORDER BY (s.last_checked_at IS NULL AND s.failure_count = 0) DESC, s.next_check_at, s.project_id
LIMIT (@p3)
`

func (q *queries) ListReadmeCandidates(ctx context.Context, arg listReadmeCandidatesParams) ([]listReadmeCandidatesRow, error) {
	var items []listReadmeCandidatesRow
	result := q.db.WithContext(ctx).Raw(listReadmeCandidates, sql.Named("p1", arg.DueAt), sql.Named("p2", arg.InitialOnly), sql.Named("p3", arg.BatchSize)).Scan(&items)
	return items, result.Error
}

const listReadmeRenderCandidates = `SELECT r.project_id, r.source_url, r.content_hash, r.content
FROM project_readmes r
LEFT JOIN project_readme_renders rendered
    ON rendered.project_id = r.project_id AND rendered.readme_hash = r.content_hash
    AND rendered.source_url = r.source_url AND rendered.renderer_version = (@p1)
WHERE rendered.project_id IS NULL
ORDER BY r.project_id
`

func (q *queries) ListReadmeRenderCandidates(ctx context.Context, rendererVersion string) ([]listReadmeRenderCandidatesRow, error) {
	var items []listReadmeRenderCandidatesRow
	result := q.db.WithContext(ctx).Raw(listReadmeRenderCandidates, sql.Named("p1", rendererVersion)).Scan(&items)
	return items, result.Error
}

const lockProjectReadme = `SELECT content_hash, source_url FROM project_readmes WHERE project_id = (@p1) FOR UPDATE
`

func (q *queries) LockProjectReadme(ctx context.Context, projectID string) (lockProjectReadmeRow, error) {
	var row lockProjectReadmeRow
	result := q.db.WithContext(ctx).Raw(lockProjectReadme, sql.Named("p1", projectID)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const pauseReadmeSync = `WITH paused AS (
 UPDATE github_api_sync_control SET paused_until=GREATEST(paused_until,(@p1)::timestamptz)
 WHERE singleton=true RETURNING paused_until
)
UPDATE readme_sync_control SET paused_until=paused.paused_until FROM paused WHERE singleton=true
`

func (q *queries) PauseReadmeSync(ctx context.Context, pausedUntil pgtype.Timestamptz) error {
	return q.db.WithContext(ctx).Exec(pauseReadmeSync, sql.Named("p1", pausedUntil)).Error
}

func (q *queries) UpsertProjectReadme(ctx context.Context, arg upsertProjectReadmeParams) error {
	return q.db.WithContext(ctx).Table("project_readmes").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"source_url", "commit_sha", "content_hash", "content", "content_bytes", "etag", "fetched_at", "updated_at"}),
	}).Create(map[string]any{
		"project_id": arg.ProjectID, "source_url": arg.SourceUrl, "commit_sha": arg.CommitSha, "content_hash": arg.ContentHash,
		"content": arg.Content, "content_bytes": arg.ContentBytes, "etag": arg.Etag, "fetched_at": arg.FetchedAt, "updated_at": gorm.Expr("now()"),
	}).Error
}

func (q *queries) UpsertProjectReadmeRender(ctx context.Context, arg upsertProjectReadmeRenderParams) error {
	return q.db.WithContext(ctx).Table("project_readme_renders").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"readme_hash", "source_url", "renderer_version", "html", "rendered_at"}),
	}).Create(map[string]any{
		"project_id": arg.ProjectID, "readme_hash": arg.ReadmeHash, "source_url": arg.SourceUrl, "renderer_version": arg.RendererVersion,
		"html": arg.Html, "rendered_at": gorm.Expr("now()"),
	}).Error
}
