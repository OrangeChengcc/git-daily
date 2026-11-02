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

-- name: LockRegistrations :exec
SELECT pg_advisory_xact_lock(734210, 1);

-- name: NextRegistrationNumber :one
SELECT (COALESCE(sum(new_registrations), 0) + 1)::bigint AS number
FROM site_daily_statistics;

-- name: RecordSiteRegistration :exec
INSERT INTO site_daily_statistics (statistic_date, new_registrations)
VALUES ((now() AT TIME ZONE 'Asia/Shanghai')::date, 1)
ON CONFLICT (statistic_date) DO UPDATE
SET new_registrations = site_daily_statistics.new_registrations + 1;

-- name: GetUser :one
SELECT *
FROM users WHERE id = sqlc.arg(id)::uuid;
