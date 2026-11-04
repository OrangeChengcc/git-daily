-- name: ListSearchSources :many
SELECT p.id, COALESCE(p.github_full_name, p.id)::text AS full_name,
       COALESCE(p.github_description, '')::text AS github_description,
       p.description, p.language, p.topics, p.tags,
       COALESCE((SELECT string_agg(array_to_string(t.aliases, ' '), ' ' ORDER BY t.slug)
          FROM project_tags pt JOIN tags t ON t.id = pt.tag_id WHERE pt.project_id = p.id), '')::text AS aliases,
       COALESCE(left(r.content, 18000), '')::text AS readme
FROM project_catalog p LEFT JOIN project_readmes r ON r.project_id = p.id
WHERE NOT p.disabled AND NOT p.archived
ORDER BY p.stars DESC NULLS LAST, p.id;

-- name: GetProjectSearchDocument :one
SELECT project_id, search_text, embedding::text AS embedding, content_hash, embedding_model,
       pipeline_version, indexed_at, created_at, updated_at
FROM project_search_documents WHERE project_id = $1;

-- name: ListSearchDocumentVersions :many
SELECT project_id, content_hash, embedding_model, pipeline_version
FROM project_search_documents WHERE embedding IS NOT NULL;

-- name: UpsertProjectSearchDocument :exec
INSERT INTO project_search_documents (project_id, search_text, embedding, content_hash, embedding_model, pipeline_version, indexed_at)
VALUES ($1, $2, sqlc.arg(embedding)::text::public.vector, $3, $4, $5, now())
ON CONFLICT (project_id) DO UPDATE SET
    search_text = EXCLUDED.search_text, embedding = EXCLUDED.embedding,
    content_hash = EXCLUDED.content_hash, embedding_model = EXCLUDED.embedding_model,
    pipeline_version = EXCLUDED.pipeline_version, indexed_at = now(), updated_at = now();

-- name: EnqueueProjectSearchIndex :exec
INSERT INTO project_search_index_jobs (project_id, search_text, content_hash, embedding_model, pipeline_version)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (project_id, content_hash, embedding_model, pipeline_version) DO UPDATE
SET status = 'pending', available_at = now(), attempts = 0, finished_at = NULL, last_error = NULL
WHERE project_search_index_jobs.status = 'succeeded'
  AND NOT EXISTS (SELECT 1 FROM project_search_documents d
    WHERE d.project_id = EXCLUDED.project_id AND d.content_hash = EXCLUDED.content_hash
      AND d.embedding_model = EXCLUDED.embedding_model AND d.pipeline_version = EXCLUDED.pipeline_version);

-- name: ClaimProjectSearchIndexJobs :many
UPDATE project_search_index_jobs SET status = 'processing', locked_at = now(), attempts = attempts + 1
WHERE id IN (
    SELECT j.id FROM project_search_index_jobs j
    WHERE j.embedding_model = sqlc.arg(model) AND j.pipeline_version = sqlc.arg(pipeline)
      AND j.attempts < 8 AND j.search_text <> ''
      AND ((j.status IN ('pending','failed') AND j.available_at <= now())
        OR (j.status = 'processing' AND j.locked_at < now() - interval '5 minutes'))
    ORDER BY j.available_at, j.id FOR UPDATE SKIP LOCKED LIMIT sqlc.arg(batch_size)
)
RETURNING id, project_id, search_text, content_hash, embedding_model, pipeline_version, attempts;

-- name: LockSearchIndexJob :one
SELECT id FROM project_search_index_jobs
WHERE id = $1 AND attempts = $2 AND status = 'processing'
FOR UPDATE;

-- name: MarkProjectSearchIndexSucceeded :exec
UPDATE project_search_index_jobs SET status = 'succeeded', finished_at = now(), locked_at = NULL, last_error = NULL
WHERE id = $1 AND attempts = $2 AND status = 'processing';

-- name: MarkProjectSearchIndexFailed :exec
UPDATE project_search_index_jobs SET status = 'failed', available_at = now() + sqlc.arg(retry_delay)::interval,
    locked_at = NULL, last_error = sqlc.arg(last_error)
WHERE id = $1 AND attempts = $2 AND status = 'processing';

-- name: SearchVectorCandidates :many
SELECT d.project_id, (1 - (d.embedding <=> sqlc.arg(embedding)::text::public.vector))::float8 AS similarity
FROM project_search_documents d JOIN projects p ON p.id = d.project_id
WHERE d.embedding IS NOT NULL AND d.embedding_model = sqlc.arg(model)
  AND d.pipeline_version = sqlc.arg(pipeline) AND NOT p.disabled AND NOT p.archived
  AND (1 - (d.embedding <=> sqlc.arg(embedding)::text::public.vector)) >= 0.52
ORDER BY d.embedding <=> sqlc.arg(embedding)::text::public.vector, d.project_id
LIMIT 60;

-- name: SearchKeywordCandidates :many
SELECT p.id AS project_id,
    (CASE WHEN lower(p.id) = lower(sqlc.arg(query)::text) OR lower(p.github_name) = lower(sqlc.arg(query)::text) THEN 100
       WHEN starts_with(lower(p.github_name), lower(sqlc.arg(query)::text)) THEN 80
       WHEN strpos(lower(p.id), lower(sqlc.arg(query)::text)) > 0 THEN 60 ELSE 0 END
     + CASE WHEN strpos(lower(COALESCE(p.github_description, '') || ' ' || p.description || ' ' || array_to_string(p.topics || p.tags, ' ')), lower(sqlc.arg(query)::text)) > 0 THEN 10 ELSE 0 END
     + ts_rank_cd(to_tsvector('simple', COALESCE(d.search_text, p.id || ' ' || COALESCE(p.github_description, ''))), plainto_tsquery('simple', sqlc.arg(query)))
    )::float8 AS keyword_score
FROM project_catalog p LEFT JOIN project_search_documents d ON d.project_id = p.id
WHERE NOT p.disabled AND NOT p.archived
  AND (strpos(lower(p.id), lower(sqlc.arg(query)::text)) > 0
    OR strpos(lower(p.github_name), lower(sqlc.arg(query)::text)) > 0
    OR strpos(lower(COALESCE(p.github_description, '') || ' ' || p.description || ' ' || array_to_string(p.topics || p.tags, ' ')), lower(sqlc.arg(query)::text)) > 0
    OR to_tsvector('simple', COALESCE(d.search_text, p.id || ' ' || COALESCE(p.github_description, ''))) @@ plainto_tsquery('simple', sqlc.arg(query)))
ORDER BY keyword_score DESC, p.stars DESC NULLS LAST, p.id LIMIT 60;

-- name: ListSearchResultProjects :many
SELECT * FROM project_catalog WHERE id = ANY(sqlc.arg(ids)::text[]);

-- name: CountCurrentSearchDocuments :one
SELECT count(*) FROM project_search_documents d JOIN projects p ON p.id = d.project_id
WHERE d.embedding IS NOT NULL AND d.embedding_model = $1 AND d.pipeline_version = $2
  AND NOT p.disabled AND NOT p.archived;

-- name: GetSearchSource :one
SELECT p.id, COALESCE(p.github_full_name, p.id)::text AS full_name,
       COALESCE(p.github_description, '')::text AS github_description,
       p.description, p.language, p.topics, p.tags,
       COALESCE((SELECT string_agg(array_to_string(t.aliases, ' '), ' ' ORDER BY t.slug)
          FROM project_tags pt JOIN tags t ON t.id = pt.tag_id WHERE pt.project_id = p.id), '')::text AS aliases,
       COALESCE(left(r.content, 18000), '')::text AS readme
FROM project_catalog p LEFT JOIN project_readmes r ON r.project_id = p.id
WHERE NOT p.disabled AND NOT p.archived AND p.id = $1
ORDER BY p.stars DESC NULLS LAST, p.id;
