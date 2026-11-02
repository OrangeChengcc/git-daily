-- name: ListProjects :many
SELECT * FROM projects ORDER BY stars DESC NULLS LAST, id ASC;

-- name: ListCategories :many
SELECT name FROM categories ORDER BY position;

-- name: SaveGitHubMetadata :exec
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
WHERE id = sqlc.arg(id);

-- name: MarkSyncFailed :exec
UPDATE projects SET sync_failed = true, sync_attempted_at = now() WHERE id = $1;

-- name: FindProjectForImport :one
SELECT id, github_id FROM projects
WHERE github_id = sqlc.arg(github_id)::bigint OR lower(id) = lower(sqlc.arg(repository_path)::text)
ORDER BY (github_id = sqlc.arg(github_id)::bigint) DESC NULLS LAST
LIMIT 1 FOR UPDATE;

-- name: InsertImportedProject :exec
INSERT INTO projects (id, github_id, github_name, description, category)
VALUES ($1, $2, $3, '', $4);

-- name: EnsureImportCategory :exec
INSERT INTO categories (name, position)
SELECT $1, COALESCE(MAX(position), 0) + 1 FROM categories
ON CONFLICT (name) DO NOTHING;

-- name: GetProjectByPath :one
SELECT * FROM projects
WHERE lower(id) = lower($1::text) OR lower(github_full_name) = lower($1::text)
ORDER BY (lower(id) = lower($1::text)) DESC, id
LIMIT 1;
