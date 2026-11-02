-- name: ListUserFavoriteProjectIDs :many
SELECT project_id
FROM user_favorites
WHERE user_id = sqlc.arg(user_id)::uuid
ORDER BY COALESCE(github_starred_at, created_at) DESC, project_id ASC;

-- name: AddUserFavorite :exec
INSERT INTO user_favorites (user_id, project_id, created_at, github_starred_at, last_github_seen_at)
VALUES (sqlc.arg(user_id)::uuid, sqlc.arg(project_id), now(), now(), now())
ON CONFLICT (user_id, project_id) DO NOTHING;

-- name: AddUserFavoriteWithStarredAt :exec
INSERT INTO user_favorites (user_id, project_id, created_at, github_starred_at, last_github_seen_at)
VALUES (sqlc.arg(user_id)::uuid, sqlc.arg(project_id), COALESCE(sqlc.arg(starred_at), now()), sqlc.arg(starred_at), now())
ON CONFLICT (user_id, project_id) DO UPDATE SET
    github_starred_at = EXCLUDED.github_starred_at,
    last_github_seen_at = now();

-- name: MarkFavoriteGitHubSeen :exec
UPDATE user_favorites
SET last_github_seen_at = now()
WHERE user_id = sqlc.arg(user_id)::uuid
  AND project_id = sqlc.arg(project_id);

-- name: RemoveMissingGitHubFavorites :exec
DELETE FROM user_favorites
WHERE user_id = sqlc.arg(user_id)::uuid
  AND github_starred_at IS NOT NULL
  AND COALESCE(last_github_seen_at, to_timestamp(0)) < sqlc.arg(sync_started_at);

-- name: ProjectExists :one
SELECT EXISTS(SELECT 1 FROM projects WHERE id = sqlc.arg(project_id));

-- name: GitHubPathForProject :one
SELECT COALESCE(NULLIF(github_full_name, ''), id)
FROM projects
WHERE id = sqlc.arg(project_id);

-- name: FindProjectIDForGitHubStar :one
SELECT id
FROM projects
WHERE github_id = sqlc.arg(github_id)::bigint
   OR lower(id) = lower(sqlc.arg(repository_path)::text)
ORDER BY (github_id = sqlc.arg(github_id)::bigint) DESC NULLS LAST
LIMIT 1;

-- name: EnsureFavoriteCategory :exec
INSERT INTO categories (name, position)
SELECT sqlc.arg(category), COALESCE(MAX(position), 0) + 1 FROM categories
ON CONFLICT (name) DO NOTHING;

-- name: InsertFavoriteProject :exec
INSERT INTO projects (id, github_id, github_name, github_full_name, description, category)
VALUES ($1, $2, $3, $4, '', $5)
ON CONFLICT (id) DO NOTHING;

-- name: RemoveUserFavorite :exec
DELETE FROM user_favorites
WHERE user_id = sqlc.arg(user_id)::uuid
  AND project_id = sqlc.arg(project_id);
