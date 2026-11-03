-- name: ListReadmeCandidates :many
SELECT p.id, COALESCE(NULLIF(p.github_full_name, ''), p.id) AS repository,
       p.default_branch, p.github_updated_at, r.fetched_at
FROM projects p
LEFT JOIN project_readmes r ON r.project_id = p.id
ORDER BY (r.project_id IS NULL) DESC, p.stars DESC NULLS LAST, p.id;

-- name: GetProjectReadme :one
SELECT project_id, source_url, commit_sha, content_hash, content, content_bytes, etag, fetched_at, updated_at
FROM project_readmes
WHERE project_id = $1;

-- name: ListCurrentProjectReadmeMedia :many
SELECT m.position, m.kind, m.url, m.alt_text, m.title, m.recommended
FROM project_readme_media m
JOIN project_readmes r ON r.project_id = m.project_id AND r.content_hash = m.readme_hash
WHERE m.project_id = $1
ORDER BY m.position;

-- name: UpsertProjectReadme :exec
INSERT INTO project_readmes (
    project_id, source_url, commit_sha, content_hash, content, content_bytes, etag, fetched_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
ON CONFLICT (project_id) DO UPDATE SET
    source_url = EXCLUDED.source_url,
    commit_sha = EXCLUDED.commit_sha,
    content_hash = EXCLUDED.content_hash,
    content = EXCLUDED.content,
    content_bytes = EXCLUDED.content_bytes,
    etag = EXCLUDED.etag,
    fetched_at = EXCLUDED.fetched_at,
    updated_at = now();

-- name: DeleteProjectReadmeMedia :exec
DELETE FROM project_readme_media WHERE project_id = $1;

-- name: InsertProjectReadmeMedia :exec
INSERT INTO project_readme_media (
    project_id, readme_hash, position, kind, url, alt_text, title, recommended
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: UpsertProjectReadmeSummary :exec
INSERT INTO project_readme_summaries (
    project_id, readme_hash, summary, status, model, prompt_version, attempts, last_error, generated_at, updated_at
)
VALUES ($1, $2, NULL, 'pending', NULL, NULL, 0, NULL, NULL, now())
ON CONFLICT (project_id) DO UPDATE SET
    readme_hash = EXCLUDED.readme_hash,
    summary = NULL,
    status = 'pending',
    model = NULL,
    prompt_version = NULL,
    attempts = 0,
    last_error = NULL,
    generated_at = NULL,
    updated_at = now()
WHERE project_readme_summaries.readme_hash IS DISTINCT FROM EXCLUDED.readme_hash;

-- name: EnqueueProjectReadmeSummary :exec
INSERT INTO project_readme_summary_jobs (project_id, readme_hash, status, attempts, available_at)
VALUES ($1, $2, 'pending', 0, now())
ON CONFLICT (project_id, readme_hash) DO UPDATE SET
    status = CASE WHEN project_readme_summary_jobs.status = 'succeeded' THEN project_readme_summary_jobs.status ELSE 'pending' END,
    available_at = CASE WHEN project_readme_summary_jobs.status = 'succeeded' THEN project_readme_summary_jobs.available_at ELSE now() END,
    last_error = NULL;

-- name: ClaimProjectReadmeSummaryJobs :many
UPDATE project_readme_summary_jobs
SET status = 'processing', locked_at = now(), attempts = attempts + 1
WHERE id IN (
    SELECT id
    FROM project_readme_summary_jobs
    WHERE status IN ('pending', 'failed') AND available_at <= now()
    ORDER BY id
    FOR UPDATE SKIP LOCKED
    LIMIT $1
)
RETURNING id, project_id, readme_hash, attempts;

-- name: MarkProjectReadmeSummarySucceeded :exec
UPDATE project_readme_summary_jobs
SET status = 'succeeded', finished_at = now(), locked_at = NULL, last_error = NULL
WHERE id = $1;

-- name: GetProjectReadmeSummaryJob :one
SELECT id, project_id, readme_hash, attempts
FROM project_readme_summary_jobs
WHERE id = $1;

-- name: MarkProjectReadmeSummaryFailed :exec
UPDATE project_readme_summary_jobs
SET status = 'failed', available_at = now() + $2::interval, locked_at = NULL, last_error = $3
WHERE id = $1;

-- name: MarkProjectReadmeSummaryStatusFailed :exec
UPDATE project_readme_summaries
SET status = 'failed', attempts = $2, last_error = $3, updated_at = now()
WHERE project_id = $1 AND readme_hash = $4;

-- name: SaveProjectReadmeSummary :exec
INSERT INTO project_readme_summaries (
    project_id, readme_hash, summary, status, model, prompt_version, attempts, last_error, generated_at, updated_at
)
VALUES ($1, $2, $3, 'ready', $4, $5, $6, NULL, now(), now())
ON CONFLICT (project_id) DO UPDATE SET
    readme_hash = EXCLUDED.readme_hash,
    summary = EXCLUDED.summary,
    status = 'ready',
    model = EXCLUDED.model,
    prompt_version = EXCLUDED.prompt_version,
    attempts = EXCLUDED.attempts,
    last_error = NULL,
    generated_at = now(),
    updated_at = now();

-- name: PublishProjectReadmeSummary :execrows
INSERT INTO project_enrichments (project_id, description, source_hash, generator_version, generated_at, updated_at)
SELECT r.project_id, sqlc.arg(description)::text, r.content_hash, sqlc.arg(generator_version)::text, now(), now()
FROM project_readmes r
WHERE r.project_id = sqlc.arg(project_id) AND r.content_hash = sqlc.arg(content_hash)
ON CONFLICT (project_id) DO UPDATE SET
    description = EXCLUDED.description,
    source_hash = EXCLUDED.source_hash,
    generator_version = EXCLUDED.generator_version,
    generated_at = EXCLUDED.generated_at,
    updated_at = now();

-- name: GetProjectReadmeDetail :one
SELECT r.source_url, r.commit_sha, r.content_hash, r.content, r.fetched_at,
       s.status AS summary_status, s.summary, s.generated_at
FROM project_readmes r
LEFT JOIN project_readme_summaries s
    ON s.project_id = r.project_id AND s.readme_hash = r.content_hash
WHERE r.project_id = $1;
