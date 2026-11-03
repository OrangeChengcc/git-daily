-- name: GetProjectSearchDocument :one
SELECT project_id, search_text, embedding, content_hash, embedding_model,
       pipeline_version, indexed_at, created_at, updated_at
FROM project_search_documents
WHERE project_id = $1;

-- name: UpsertProjectSearchDocument :exec
INSERT INTO project_search_documents (
    project_id, search_text, embedding, content_hash, embedding_model,
    pipeline_version, indexed_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, now())
ON CONFLICT (project_id) DO UPDATE SET
    search_text = EXCLUDED.search_text,
    embedding = EXCLUDED.embedding,
    content_hash = EXCLUDED.content_hash,
    embedding_model = EXCLUDED.embedding_model,
    pipeline_version = EXCLUDED.pipeline_version,
    indexed_at = EXCLUDED.indexed_at,
    updated_at = now();

-- name: EnqueueProjectSearchIndex :exec
INSERT INTO project_search_index_jobs (
    project_id, content_hash, embedding_model, pipeline_version,
    status, attempts, available_at
)
VALUES ($1, $2, $3, $4, 'pending', 0, now())
ON CONFLICT (project_id, content_hash, embedding_model, pipeline_version) DO UPDATE SET
    status = CASE
        WHEN project_search_index_jobs.status = 'succeeded'
            THEN project_search_index_jobs.status
        ELSE 'pending'
    END,
    available_at = CASE
        WHEN project_search_index_jobs.status = 'succeeded'
            THEN project_search_index_jobs.available_at
        ELSE now()
    END,
    last_error = NULL;

-- name: ClaimProjectSearchIndexJobs :many
UPDATE project_search_index_jobs
SET status = 'processing', locked_at = now(), attempts = attempts + 1
WHERE id IN (
    SELECT id
    FROM project_search_index_jobs
    WHERE status IN ('pending', 'failed') AND available_at <= now()
    ORDER BY id
    FOR UPDATE SKIP LOCKED
    LIMIT $1
)
RETURNING id, project_id, content_hash, embedding_model, pipeline_version, attempts;

-- name: MarkProjectSearchIndexSucceeded :exec
UPDATE project_search_index_jobs
SET status = 'succeeded', finished_at = now(), locked_at = NULL, last_error = NULL
WHERE id = $1;

-- name: MarkProjectSearchIndexFailed :exec
UPDATE project_search_index_jobs
SET status = 'failed', available_at = now() + $2::interval,
    locked_at = NULL, last_error = $3
WHERE id = $1;
