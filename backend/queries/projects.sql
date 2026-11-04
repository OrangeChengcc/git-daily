-- name: ListProjects :many
SELECT * FROM project_catalog ORDER BY stars DESC NULLS LAST, id ASC;

-- name: ListTags :many
SELECT name FROM tags ORDER BY display_order, slug;

-- name: SaveGitHubMetadata :execrows
UPDATE projects SET
    github_id = sqlc.arg(github_id), github_description = sqlc.arg(github_description), language = sqlc.arg(language),
    stars = sqlc.arg(stars), forks = sqlc.arg(forks), github_created_at = sqlc.arg(github_created_at),
    github_updated_at = sqlc.arg(github_updated_at), pushed_at = sqlc.arg(pushed_at), open_issues = sqlc.arg(open_issues),
    default_branch = sqlc.arg(default_branch), topics = sqlc.arg(topics), homepage = sqlc.arg(homepage), archived = sqlc.arg(archived),
    github_name = sqlc.arg(github_name), github_full_name = sqlc.arg(github_full_name), html_url = sqlc.arg(html_url),
    subscribers_count = COALESCE(sqlc.narg(subscribers_count)::bigint, subscribers_count), disabled = sqlc.arg(disabled), visibility = sqlc.arg(visibility),
    is_fork = sqlc.arg(is_fork), is_template = sqlc.arg(is_template), clone_url = sqlc.arg(clone_url), ssh_url = sqlc.arg(ssh_url),
    owner_login = sqlc.arg(owner_login), owner_avatar_url = sqlc.arg(owner_avatar_url), license = sqlc.arg(license),
    synced_at = now(), sync_attempted_at = now(), sync_failed = false
WHERE id = sqlc.arg(id)
AND (synced_at IS NULL OR sync_failed OR ROW(github_id, github_description, language, stars, forks, github_created_at, github_updated_at, pushed_at, open_issues, default_branch, topics, homepage, archived, github_name, github_full_name, html_url, subscribers_count, disabled, visibility, is_fork, is_template, clone_url, ssh_url, owner_login, owner_avatar_url, license)
 IS DISTINCT FROM ROW(sqlc.arg(github_id), sqlc.arg(github_description), sqlc.arg(language), sqlc.arg(stars), sqlc.arg(forks), sqlc.arg(github_created_at), sqlc.arg(github_updated_at), sqlc.arg(pushed_at), sqlc.arg(open_issues), sqlc.arg(default_branch), sqlc.arg(topics), sqlc.arg(homepage), sqlc.arg(archived), sqlc.arg(github_name), sqlc.arg(github_full_name), sqlc.arg(html_url), COALESCE(sqlc.narg(subscribers_count)::bigint, subscribers_count), sqlc.arg(disabled), sqlc.arg(visibility), sqlc.arg(is_fork), sqlc.arg(is_template), sqlc.arg(clone_url), sqlc.arg(ssh_url), sqlc.arg(owner_login), sqlc.arg(owner_avatar_url), sqlc.arg(license)));

-- name: MarkSyncFailed :execrows
UPDATE projects SET sync_failed = true, sync_attempted_at = now() WHERE id = $1 AND NOT sync_failed;

-- name: FindProjectForImport :one
SELECT id, github_id FROM projects
WHERE github_id = sqlc.arg(github_id)::bigint OR lower(id) = lower(sqlc.arg(repository_path)::text)
ORDER BY (github_id = sqlc.arg(github_id)::bigint) DESC NULLS LAST
LIMIT 1 FOR UPDATE;

-- name: InsertImportedProject :exec
INSERT INTO projects (id, github_id, github_name)
VALUES ($1, $2, $3);

-- name: GetProjectByPath :one
SELECT * FROM project_catalog
WHERE lower(id) = lower($1::text) OR lower(github_full_name) = lower($1::text)
ORDER BY (lower(id) = lower($1::text)) DESC, id
LIMIT 1;


-- name: ListProjectSyncCandidates :many
SELECT p.id,p.github_id,COALESCE(NULLIF(p.github_full_name,''),p.id) AS repository,s.failure_count
FROM project_sync_state s JOIN projects p ON p.id=s.project_id
WHERE s.next_check_at <= sqlc.arg(due_at)::timestamptz
ORDER BY (s.last_checked_at IS NULL AND s.failure_count=0) DESC,s.next_check_at,s.project_id
LIMIT sqlc.arg(batch_size);

-- name: CompleteProjectCheck :exec
UPDATE project_sync_state SET last_checked_at=sqlc.arg(checked_at),last_attempted_at=sqlc.arg(checked_at),
 next_check_at=sqlc.arg(next_check_at),failure_count=0 WHERE project_id=sqlc.arg(project_id);

-- name: FailProjectCheck :exec
UPDATE project_sync_state SET last_attempted_at=sqlc.arg(checked_at),next_check_at=sqlc.arg(next_check_at),
 failure_count=failure_count+1 WHERE project_id=sqlc.arg(project_id);

-- name: GetProjectSyncPause :one
SELECT paused_until FROM github_api_sync_control WHERE singleton=true;

-- name: PauseProjectSync :exec
WITH paused AS (
 UPDATE github_api_sync_control SET paused_until=GREATEST(paused_until,sqlc.arg(paused_until)::timestamptz)
 WHERE singleton=true RETURNING paused_until
)
UPDATE readme_sync_control SET paused_until=paused.paused_until FROM paused WHERE singleton=true;

-- name: GetReusableProjectByPath :one
SELECT p.* FROM project_catalog p JOIN project_sync_state s ON s.project_id=p.id
WHERE lower(COALESCE(NULLIF(p.github_full_name,''),p.id))=lower(sqlc.arg(repository)::text)
 AND p.synced_at IS NOT NULL AND p.stars IS NOT NULL AND s.next_check_at > sqlc.arg(due_at)::timestamptz
LIMIT 1;
