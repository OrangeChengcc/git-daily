package postgres

import (
	"context"
	"database/sql"
	"errors"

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

func (q *queries) DeleteProjectReadmeMedia(ctx context.Context, projectID string) error {
	return q.db.WithContext(ctx).Where("project_id = ?", projectID).Delete(&projectReadmeMediumRow{}).Error
}

func (q *queries) GetProjectReadme(ctx context.Context, projectID string) (projectReadmeRow, error) {
	var row projectReadmeRow
	err := q.db.WithContext(ctx).Where("project_id = ?", projectID).Take(&row).Error
	return row, rowError(err)
}

const getProjectReadmeDetail = `SELECT r.source_url, r.commit_sha, r.content_hash,
       CASE WHEN (@p3)::boolean THEN '' ELSE r.content END AS content, r.fetched_at,
       rendered.html, rendered.rendered_at
FROM project_readmes r
LEFT JOIN project_readme_renders rendered
    ON rendered.project_id = r.project_id AND rendered.readme_hash = r.content_hash
    AND rendered.source_url = r.source_url AND rendered.renderer_version = (@p1)
WHERE r.project_id = (@p2) AND EXISTS (SELECT 1 FROM projects p WHERE p.id=r.project_id AND p.visibility='public')
AND NOT EXISTS (SELECT 1 FROM project_tasks s WHERE s.project_id = r.project_id AND s.task_type='readme' AND s.last_result = 'missing')
`

func (q *queries) GetProjectReadmeDetail(ctx context.Context, arg getProjectReadmeDetailParams) (getProjectReadmeDetailRow, error) {
	var row getProjectReadmeDetailRow
	result := q.db.WithContext(ctx).Raw(getProjectReadmeDetail, sql.Named("p1", arg.RendererVersion), sql.Named("p2", arg.ProjectID), sql.Named("p3", arg.ExcludeContent)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

func (q *queries) GetReadmeSyncState(ctx context.Context, projectID string) (projectReadmeSyncStateRow, error) {
	var row projectReadmeSyncStateRow
	result := q.db.WithContext(ctx).Raw(`SELECT CASE WHEN last_result='missing' THEN 'missing'
 WHEN status='failed' THEN 'failed' WHEN last_succeeded_at IS NOT NULL THEN 'ready' ELSE 'pending' END AS status,next_run_at AS next_check_at,last_succeeded_at AS last_checked_at,failure_count
 FROM project_tasks WHERE project_id=? AND task_type='readme'`, projectID).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

func (q *queries) InsertProjectReadmeMedia(ctx context.Context, arg insertProjectReadmeMediaParams) error {
	row := projectReadmeMediumRow{ProjectID: arg.ProjectID, ReadmeHash: arg.ReadmeHash, Position: arg.Position, Kind: arg.Kind, Url: arg.Url, AltText: arg.AltText, Title: arg.Title, Recommended: arg.Recommended}
	return q.db.WithContext(ctx).Create(&row).Error
}

const listCurrentProjectReadmeMedia = `SELECT m.position, m.kind, m.url, m.alt_text, m.title, m.recommended
FROM project_readme_media m
JOIN project_readmes r ON r.project_id = m.project_id AND r.content_hash = m.readme_hash
WHERE m.project_id = (@p1) AND EXISTS (SELECT 1 FROM projects p WHERE p.id=m.project_id AND p.visibility='public')
AND NOT EXISTS (SELECT 1 FROM project_tasks s WHERE s.project_id = m.project_id AND s.task_type='readme' AND s.last_result = 'missing')
ORDER BY m.position
`

func (q *queries) ListCurrentProjectReadmeMedia(ctx context.Context, projectID string) ([]listCurrentProjectReadmeMediaRow, error) {
	var items []listCurrentProjectReadmeMediaRow
	result := q.db.WithContext(ctx).Raw(listCurrentProjectReadmeMedia, sql.Named("p1", projectID)).Scan(&items)
	return items, result.Error
}

const listReadmeRenderCandidates = `SELECT r.project_id, r.source_url, r.content_hash, r.content
FROM project_readmes r
LEFT JOIN project_readme_renders rendered
    ON rendered.project_id = r.project_id AND rendered.readme_hash = r.content_hash
    AND rendered.source_url = r.source_url AND rendered.renderer_version = (@p1)
WHERE rendered.project_id IS NULL AND EXISTS (SELECT 1 FROM projects p WHERE p.id=r.project_id AND p.visibility='public')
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
