package search

import (
	"context"
	"database/sql"

	"gorm.io/gorm"
)

type queries struct{ db *gorm.DB }

func newQueries(database *gorm.DB) *queries    { return &queries{db: database} }
func (q *queries) WithTx(tx *gorm.DB) *queries { return newQueries(tx) }

const claimProjectSearchIndexJobs = `UPDATE project_search_index_jobs SET status = 'processing', locked_at = now(), attempts = attempts + 1
WHERE id IN (
    SELECT j.id FROM project_search_index_jobs j
    WHERE j.embedding_model = (@p1) AND j.pipeline_version = (@p2)
      AND j.attempts < 8 AND j.search_text <> ''
      AND ((j.status IN ('pending','failed') AND j.available_at <= now())
        OR (j.status = 'processing' AND j.locked_at < now() - interval '5 minutes'))
    ORDER BY j.available_at, j.id FOR UPDATE SKIP LOCKED LIMIT (@p3)
)
RETURNING id, project_id, search_text, content_hash, embedding_model, pipeline_version, attempts
`

func (q *queries) ClaimProjectSearchIndexJobs(ctx context.Context, arg claimProjectSearchIndexJobsParams) ([]claimProjectSearchIndexJobsRow, error) {
	var items []claimProjectSearchIndexJobsRow
	result := q.db.WithContext(ctx).Raw(claimProjectSearchIndexJobs, sql.Named("p1", arg.Model), sql.Named("p2", arg.Pipeline), sql.Named("p3", arg.BatchSize)).Scan(&items)
	return items, result.Error
}

const countCurrentSearchDocuments = `SELECT count(*) FROM project_search_documents d JOIN projects p ON p.id = d.project_id
WHERE d.embedding IS NOT NULL AND d.embedding_model = (@p1) AND d.pipeline_version = (@p2)
  AND NOT p.disabled AND NOT p.archived
`

func (q *queries) CountCurrentSearchDocuments(ctx context.Context, arg countCurrentSearchDocumentsParams) (int64, error) {
	row := q.db.WithContext(ctx).Raw(countCurrentSearchDocuments, sql.Named("p1", arg.EmbeddingModel), sql.Named("p2", arg.PipelineVersion)).Row()
	var count int64
	err := row.Scan(&count)
	return count, err
}

const enqueueProjectSearchIndex = `INSERT INTO project_search_index_jobs (project_id, search_text, content_hash, embedding_model, pipeline_version)
VALUES ((@p1), (@p2), (@p3), (@p4), (@p5))
ON CONFLICT (project_id, content_hash, embedding_model, pipeline_version) DO UPDATE
SET status = 'pending', available_at = now(), attempts = 0, finished_at = NULL, last_error = NULL
WHERE project_search_index_jobs.status = 'succeeded'
  AND NOT EXISTS (SELECT 1 FROM project_search_documents d
    WHERE d.project_id = EXCLUDED.project_id AND d.content_hash = EXCLUDED.content_hash
      AND d.embedding_model = EXCLUDED.embedding_model AND d.pipeline_version = EXCLUDED.pipeline_version)
`

func (q *queries) EnqueueProjectSearchIndex(ctx context.Context, arg enqueueProjectSearchIndexParams) error {
	return q.db.WithContext(ctx).Exec(enqueueProjectSearchIndex, sql.Named("p1", arg.ProjectID), sql.Named("p2", arg.SearchText), sql.Named("p3", arg.ContentHash), sql.Named("p4", arg.EmbeddingModel), sql.Named("p5", arg.PipelineVersion)).Error
}

const getProjectSearchDocument = `SELECT project_id, search_text, embedding::text AS embedding, content_hash, embedding_model,
       pipeline_version, indexed_at, created_at, updated_at
FROM project_search_documents WHERE project_id = (@p1)
`

func (q *queries) GetProjectSearchDocument(ctx context.Context, projectID string) (getProjectSearchDocumentRow, error) {
	var row getProjectSearchDocumentRow
	result := q.db.WithContext(ctx).Raw(getProjectSearchDocument, sql.Named("p1", projectID)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const getSearchSource = `SELECT p.id, COALESCE(p.github_full_name, p.id)::text AS full_name,
       COALESCE(p.github_description, '')::text AS github_description,
       p.description, p.language, p.topics,
       COALESCE(left(r.content, 18000), '')::text AS readme
FROM project_catalog p LEFT JOIN project_readmes r ON r.project_id = p.id
WHERE NOT p.disabled AND NOT p.archived AND p.id = (@p1)
ORDER BY p.stars DESC NULLS LAST, p.id
`

func (q *queries) GetSearchSource(ctx context.Context, id string) (getSearchSourceRow, error) {
	var row getSearchSourceRow
	result := q.db.WithContext(ctx).Raw(getSearchSource, sql.Named("p1", id)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const listSearchDocumentVersions = `SELECT project_id, content_hash, embedding_model, pipeline_version
FROM project_search_documents WHERE embedding IS NOT NULL
`

func (q *queries) ListSearchDocumentVersions(ctx context.Context) ([]listSearchDocumentVersionsRow, error) {
	var items []listSearchDocumentVersionsRow
	result := q.db.WithContext(ctx).Raw(listSearchDocumentVersions).Scan(&items)
	return items, result.Error
}

const listSearchSources = `SELECT p.id, COALESCE(p.github_full_name, p.id)::text AS full_name,
       COALESCE(p.github_description, '')::text AS github_description,
       p.description, p.language, p.topics,
       COALESCE(left(r.content, 18000), '')::text AS readme
FROM project_catalog p LEFT JOIN project_readmes r ON r.project_id = p.id
WHERE NOT p.disabled AND NOT p.archived
ORDER BY p.stars DESC NULLS LAST, p.id
`

func (q *queries) ListSearchSources(ctx context.Context) ([]listSearchSourcesRow, error) {
	var items []listSearchSourcesRow
	result := q.db.WithContext(ctx).Raw(listSearchSources).Scan(&items)
	return items, result.Error
}

const lockSearchIndexJob = `SELECT id FROM project_search_index_jobs
WHERE id = (@p1) AND attempts = (@p2) AND status = 'processing'
FOR UPDATE
`

func (q *queries) LockSearchIndexJob(ctx context.Context, arg lockSearchIndexJobParams) (int64, error) {
	row := q.db.WithContext(ctx).Raw(lockSearchIndexJob, sql.Named("p1", arg.ID), sql.Named("p2", arg.Attempts)).Row()
	var id int64
	err := row.Scan(&id)
	return id, err
}

const markProjectSearchIndexFailed = `UPDATE project_search_index_jobs SET status = 'failed', available_at = now() + (@p3)::interval,
    locked_at = NULL, last_error = (@p4)
WHERE id = (@p1) AND attempts = (@p2) AND status = 'processing'
`

func (q *queries) MarkProjectSearchIndexFailed(ctx context.Context, arg markProjectSearchIndexFailedParams) error {
	return q.db.WithContext(ctx).Exec(markProjectSearchIndexFailed, sql.Named("p1", arg.ID), sql.Named("p2", arg.Attempts), sql.Named("p3", arg.RetryDelay), sql.Named("p4", arg.LastError)).Error
}

const markProjectSearchIndexSucceeded = `UPDATE project_search_index_jobs SET status = 'succeeded', finished_at = now(), locked_at = NULL, last_error = NULL
WHERE id = (@p1) AND attempts = (@p2) AND status = 'processing'
`

func (q *queries) MarkProjectSearchIndexSucceeded(ctx context.Context, arg markProjectSearchIndexSucceededParams) error {
	return q.db.WithContext(ctx).Exec(markProjectSearchIndexSucceeded, sql.Named("p1", arg.ID), sql.Named("p2", arg.Attempts)).Error
}

const searchKeywordCandidates = `SELECT p.id AS project_id,
    (CASE WHEN lower(p.id) = lower((@p1)::text) OR lower(p.github_name) = lower((@p1)::text) THEN 100
       WHEN starts_with(lower(p.github_name), lower((@p1)::text)) THEN 80
       WHEN strpos(lower(p.id), lower((@p1)::text)) > 0 THEN 60 ELSE 0 END
     + CASE WHEN strpos(lower(COALESCE(p.github_description, '') || ' ' || p.description || ' ' || array_to_string(p.topics, ' ')), lower((@p1)::text)) > 0 THEN 10 ELSE 0 END
     + ts_rank_cd(to_tsvector('simple', COALESCE(d.search_text, p.id || ' ' || COALESCE(p.github_description, ''))), plainto_tsquery('simple', (@p1)))
    )::float8 AS keyword_score
FROM project_catalog p LEFT JOIN project_search_documents d ON d.project_id = p.id
WHERE NOT p.disabled AND NOT p.archived
  AND (strpos(lower(p.id), lower((@p1)::text)) > 0
    OR strpos(lower(p.github_name), lower((@p1)::text)) > 0
    OR strpos(lower(COALESCE(p.github_description, '') || ' ' || p.description || ' ' || array_to_string(p.topics, ' ')), lower((@p1)::text)) > 0
    OR to_tsvector('simple', COALESCE(d.search_text, p.id || ' ' || COALESCE(p.github_description, ''))) @@ plainto_tsquery('simple', (@p1)))
ORDER BY keyword_score DESC, p.stars DESC NULLS LAST, p.id LIMIT 60
`

func (q *queries) SearchKeywordCandidates(ctx context.Context, query string) ([]searchKeywordCandidatesRow, error) {
	var items []searchKeywordCandidatesRow
	result := q.db.WithContext(ctx).Raw(searchKeywordCandidates, sql.Named("p1", query)).Scan(&items)
	return items, result.Error
}

const searchVectorCandidates = `SELECT d.project_id, (1 - (d.embedding <=> (@p1)::text::public.vector))::float8 AS similarity
FROM project_search_documents d JOIN projects p ON p.id = d.project_id
WHERE d.embedding IS NOT NULL AND d.embedding_model = (@p2)
  AND d.pipeline_version = (@p3) AND NOT p.disabled AND NOT p.archived
  AND (1 - (d.embedding <=> (@p1)::text::public.vector)) >= 0.52
ORDER BY d.embedding <=> (@p1)::text::public.vector, d.project_id
LIMIT 60
`

func (q *queries) SearchVectorCandidates(ctx context.Context, arg searchVectorCandidatesParams) ([]searchVectorCandidatesRow, error) {
	var items []searchVectorCandidatesRow
	result := q.db.WithContext(ctx).Raw(searchVectorCandidates, sql.Named("p1", arg.Embedding), sql.Named("p2", arg.Model), sql.Named("p3", arg.Pipeline)).Scan(&items)
	return items, result.Error
}

const upsertProjectSearchDocument = `INSERT INTO project_search_documents (project_id, search_text, embedding, content_hash, embedding_model, pipeline_version, indexed_at)
VALUES ((@p1), (@p2), (@p6)::text::public.vector, (@p3), (@p4), (@p5), now())
ON CONFLICT (project_id) DO UPDATE SET
    search_text = EXCLUDED.search_text, embedding = EXCLUDED.embedding,
    content_hash = EXCLUDED.content_hash, embedding_model = EXCLUDED.embedding_model,
    pipeline_version = EXCLUDED.pipeline_version, indexed_at = now(), updated_at = now()
`

func (q *queries) UpsertProjectSearchDocument(ctx context.Context, arg upsertProjectSearchDocumentParams) error {
	return q.db.WithContext(ctx).Exec(upsertProjectSearchDocument, sql.Named("p1", arg.ProjectID), sql.Named("p2", arg.SearchText), sql.Named("p3", arg.ContentHash), sql.Named("p4", arg.EmbeddingModel), sql.Named("p5", arg.PipelineVersion), sql.Named("p6", arg.Embedding)).Error
}
