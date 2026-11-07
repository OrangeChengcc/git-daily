package description

import (
	"context"
	"database/sql"
	"time"

	"gorm.io/gorm"
)

type Repository struct{ database *gorm.DB }

func NewRepository(database *gorm.DB) *Repository { return &Repository{database: database} }

func (r *Repository) EnsureDescriptionJobs(ctx context.Context) error {
	tx := r.database.WithContext(ctx)
	const resetQuery = `UPDATE project_enrichments e
SET status = 'pending', available_at = now(), locked_at = NULL,
    last_error = NULL, updated_at = now()
FROM projects p
WHERE p.id = e.project_id
  AND p.synced_at IS NOT NULL
  AND e.status = 'ready'
  AND btrim(e.description) = ''`
	if err := tx.Exec(resetQuery).Error; err != nil {
		return err
	}
	const query = `INSERT INTO project_enrichments (project_id, description, status)
SELECT p.id, '', 'pending'
FROM projects p
LEFT JOIN project_enrichments e ON e.project_id = p.id
WHERE p.synced_at IS NOT NULL AND e.project_id IS NULL
ON CONFLICT (project_id) DO NOTHING`
	return tx.Exec(query).Error
}

func (r *Repository) ClaimDescriptionJobs(ctx context.Context, batchSize int32) ([]DescriptionJob, error) {
	const query = `UPDATE project_enrichments e
SET status = 'processing', locked_at = now(), attempts = e.attempts + 1, updated_at = now()
FROM (
    SELECT e.project_id
    FROM project_enrichments e
    JOIN projects p ON p.id = e.project_id
    WHERE p.synced_at IS NOT NULL
      AND (
        (e.status IN ('pending', 'failed') AND e.available_at <= now())
        OR (e.status = 'processing' AND e.locked_at < now() - interval '5 minutes')
      )
    ORDER BY e.available_at, e.project_id
    FOR UPDATE OF e SKIP LOCKED
    LIMIT @p1
) due
JOIN projects p ON p.id = due.project_id
WHERE e.project_id = due.project_id
RETURNING e.project_id, COALESCE(p.github_name, '') AS name,
          COALESCE(p.github_description, '') AS github_description,
          COALESCE(p.topics, '{}') AS topics, e.attempts`
	var rows []descriptionJobRow
	if err := r.database.WithContext(ctx).Raw(query, sql.Named("p1", batchSize)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	jobs := make([]DescriptionJob, len(rows))
	for i, row := range rows {
		jobs[i] = DescriptionJob{ProjectID: row.ProjectID, Name: row.Name, GitHubDescription: row.GitHubDescription, Topics: append([]string{}, row.Topics...), Attempts: row.Attempts}
	}
	return jobs, nil
}

func (r *Repository) MarkDescriptionReady(ctx context.Context, projectID string, attempts int32, description string) (bool, error) {
	const query = `UPDATE project_enrichments
SET description = CASE WHEN btrim(description) = '' THEN @p3 ELSE description END,
    status = 'ready', locked_at = NULL, last_error = NULL, updated_at = now()
WHERE project_id = @p1 AND attempts = @p2 AND status = 'processing'`
	result := r.database.WithContext(ctx).Exec(query,
		sql.Named("p1", projectID), sql.Named("p2", attempts), sql.Named("p3", description))
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) MarkDescriptionFailed(ctx context.Context, projectID string, attempts int32, retryAfter time.Duration, message string) error {
	const query = `UPDATE project_enrichments
SET status = 'failed', available_at = now() + (@p3 * interval '1 second'),
    locked_at = NULL, last_error = @p4, updated_at = now()
WHERE project_id = @p1 AND attempts = @p2 AND status = 'processing'`
	return r.database.WithContext(ctx).Exec(query,
		sql.Named("p1", projectID), sql.Named("p2", attempts), sql.Named("p3", int64(retryAfter/time.Second)), sql.Named("p4", truncateDescriptionError(message))).Error
}

func (r *Repository) MarkDescriptionSkipped(ctx context.Context, projectID string, attempts int32, message string) error {
	const query = `UPDATE project_enrichments
SET status = 'skipped', available_at = now(), locked_at = NULL,
    last_error = @p3, updated_at = now()
WHERE project_id = @p1 AND attempts = @p2 AND status = 'processing'`
	return r.database.WithContext(ctx).Exec(query,
		sql.Named("p1", projectID), sql.Named("p2", attempts), sql.Named("p3", truncateDescriptionError(message))).Error
}

func truncateDescriptionError(value string) string {
	runes := []rune(value)
	if len(runes) > 1000 {
		return string(runes[:1000])
	}
	return value
}

var _ DescriptionStore = (*Repository)(nil)
