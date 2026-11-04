-- name: ListReadmeCandidates :many
SELECT p.id, COALESCE(NULLIF(p.github_full_name, ''), p.id) AS repository,
       s.failure_count
FROM project_readme_sync_state s
JOIN projects p ON p.id = s.project_id
WHERE s.next_check_at <= sqlc.arg(due_at)::timestamptz
  AND (NOT sqlc.arg(initial_only)::boolean OR (s.last_checked_at IS NULL AND s.failure_count = 0))
ORDER BY (s.last_checked_at IS NULL AND s.failure_count = 0) DESC, s.next_check_at, s.project_id
LIMIT sqlc.arg(batch_size);

-- name: GetReadmeSyncState :one
SELECT * FROM project_readme_sync_state WHERE project_id = $1;

-- name: CompleteReadmeCheck :exec
UPDATE project_readme_sync_state
SET status = sqlc.arg(status), last_checked_at = sqlc.arg(checked_at),
    next_check_at = sqlc.arg(next_check_at), failure_count = 0
WHERE project_id = sqlc.arg(project_id);

-- name: FailReadmeCheck :exec
UPDATE project_readme_sync_state
SET status = CASE WHEN status = 'missing' THEN status ELSE 'failed' END,
    failure_count = failure_count + 1, next_check_at = sqlc.arg(next_check_at)
WHERE project_id = sqlc.arg(project_id);

-- name: GetReadmeSyncPause :one
SELECT paused_until FROM github_api_sync_control WHERE singleton = true;

-- name: PauseReadmeSync :exec
WITH paused AS (
 UPDATE github_api_sync_control SET paused_until=GREATEST(paused_until,sqlc.arg(paused_until)::timestamptz)
 WHERE singleton=true RETURNING paused_until
)
UPDATE readme_sync_control SET paused_until=paused.paused_until FROM paused WHERE singleton=true;

-- name: GetProjectReadme :one
SELECT project_id, source_url, commit_sha, content_hash, content, content_bytes, etag, fetched_at, updated_at
FROM project_readmes
WHERE project_id = $1;

-- name: ListCurrentProjectReadmeMedia :many
SELECT m.position, m.kind, m.url, m.alt_text, m.title, m.recommended
FROM project_readme_media m
JOIN project_readmes r ON r.project_id = m.project_id AND r.content_hash = m.readme_hash
WHERE m.project_id = $1
AND NOT EXISTS (SELECT 1 FROM project_readme_sync_state s WHERE s.project_id = m.project_id AND s.status = 'missing')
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

-- name: GetProjectReadmeDetail :one
SELECT r.source_url, r.commit_sha, r.content_hash, r.content, r.fetched_at,
       rendered.html, rendered.rendered_at
FROM project_readmes r
LEFT JOIN project_readme_renders rendered
    ON rendered.project_id = r.project_id AND rendered.readme_hash = r.content_hash
    AND rendered.source_url = r.source_url AND rendered.renderer_version = sqlc.arg(renderer_version)
WHERE r.project_id = sqlc.arg(project_id)
AND NOT EXISTS (SELECT 1 FROM project_readme_sync_state s WHERE s.project_id = r.project_id AND s.status = 'missing');

-- name: ListReadmeRenderCandidates :many
SELECT r.project_id, r.source_url, r.content_hash, r.content
FROM project_readmes r
LEFT JOIN project_readme_renders rendered
    ON rendered.project_id = r.project_id AND rendered.readme_hash = r.content_hash
    AND rendered.source_url = r.source_url AND rendered.renderer_version = sqlc.arg(renderer_version)
WHERE rendered.project_id IS NULL
ORDER BY r.project_id;

-- name: LockProjectReadme :one
SELECT content_hash, source_url FROM project_readmes WHERE project_id = $1 FOR UPDATE;

-- name: UpsertProjectReadmeRender :exec
INSERT INTO project_readme_renders (project_id, readme_hash, source_url, renderer_version, html, rendered_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (project_id) DO UPDATE SET
    readme_hash = EXCLUDED.readme_hash,
    source_url = EXCLUDED.source_url,
    renderer_version = EXCLUDED.renderer_version,
    html = EXCLUDED.html,
    rendered_at = now();
