-- name: ListProjects :many
SELECT * FROM projects ORDER BY stars DESC NULLS LAST, id ASC;

-- name: ListCategories :many
SELECT name FROM categories ORDER BY position;

-- name: SaveGitHubMetadata :exec
UPDATE projects SET
    github_id = $2, github_description = $3, language = $4,
    stars = $5, forks = $6, github_created_at = $7,
    github_updated_at = $8, pushed_at = $9, open_issues = $10,
    default_branch = $11, topics = $12, homepage = $13, archived = $14,
    github_name = $15, github_full_name = $16, html_url = $17,
    subscribers_count = $18, disabled = $19, visibility = $20,
    is_fork = $21, is_template = $22, clone_url = $23, ssh_url = $24,
    owner_login = $25, owner_avatar_url = $26, license = $27,
    synced_at = now(), sync_attempted_at = now(), sync_failed = false
WHERE id = $1;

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
