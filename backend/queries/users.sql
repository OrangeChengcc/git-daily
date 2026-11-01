-- name: UpdateGitHubUser :one
UPDATE users SET
    github_login = $2,
    display_name = $3,
    avatar_url = $4,
    updated_at = now(),
    last_login_at = now()
WHERE github_id = $1
RETURNING *;

-- name: CreateGitHubUser :one
INSERT INTO users (github_id, github_login, display_name, avatar_url, registration_number)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: LockRegistrationCounter :one
SELECT value FROM site_counters WHERE name = 'registrations' FOR UPDATE;

-- name: NextRegistrationNumber :one
UPDATE site_counters SET value = value + 1 WHERE name = 'registrations' RETURNING value;

-- name: GetUser :one
SELECT *
FROM users WHERE id = sqlc.arg(id)::uuid;
