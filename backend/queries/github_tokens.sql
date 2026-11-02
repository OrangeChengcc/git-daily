-- name: SaveGitHubToken :exec
INSERT INTO user_github_tokens (
    user_id, access_token, refresh_token, access_token_expires_at,
    refresh_token_expires_at, scopes, updated_at, revoked_at
)
VALUES ($1::uuid, $2, $3, $4, $5, $6, now(), NULL)
ON CONFLICT (user_id) DO UPDATE SET
    access_token = EXCLUDED.access_token,
    refresh_token = EXCLUDED.refresh_token,
    access_token_expires_at = EXCLUDED.access_token_expires_at,
    refresh_token_expires_at = EXCLUDED.refresh_token_expires_at,
    scopes = EXCLUDED.scopes,
    updated_at = now(),
    revoked_at = NULL;

-- name: GetGitHubToken :one
SELECT access_token, refresh_token, access_token_expires_at,
       refresh_token_expires_at, scopes, revoked_at
FROM user_github_tokens
WHERE user_id = $1::uuid;

-- name: RevokeGitHubToken :exec
UPDATE user_github_tokens
SET revoked_at = now(), updated_at = now()
WHERE user_id = $1::uuid;

-- name: ListGitHubTokenUserIDs :many
SELECT user_id
FROM user_github_tokens
WHERE revoked_at IS NULL
ORDER BY updated_at ASC, user_id ASC;
