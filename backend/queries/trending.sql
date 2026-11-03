-- name: ListStarSyncCandidates :many
SELECT sqlc.embed(p)
FROM project_catalog p
LEFT JOIN project_trending_stats s ON s.project_id = p.id
WHERE NOT p.archived AND NOT p.disabled AND NOT p.is_fork
    AND p.visibility = 'public' AND p.synced_at IS NOT NULL
    AND (s.sync_attempted_at IS NULL OR s.sync_attempted_at < sqlc.arg(due_before)::timestamptz)
ORDER BY s.sync_attempted_at ASC NULLS FIRST, p.stars DESC NULLS LAST, p.id;

-- name: SaveStarWeek :exec
INSERT INTO project_star_history (project_id, week_start, weekly_total, daily_counts, fetched_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (project_id, week_start) DO UPDATE SET
    weekly_total = EXCLUDED.weekly_total,
    daily_counts = EXCLUDED.daily_counts,
    fetched_at = EXCLUDED.fetched_at;

-- name: SaveTrendingStats :exec
INSERT INTO project_trending_stats (project_id, stars_today, stars_7d, stars_30d, calculated_at, sync_attempted_at, sync_failed)
VALUES ($1, $2, $3, $4, $5, $5, false)
ON CONFLICT (project_id) DO UPDATE SET
    stars_today = EXCLUDED.stars_today, stars_7d = EXCLUDED.stars_7d, stars_30d = EXCLUDED.stars_30d,
    calculated_at = EXCLUDED.calculated_at, sync_attempted_at = EXCLUDED.sync_attempted_at, sync_failed = false;

-- name: MarkStarSyncFailed :exec
INSERT INTO project_trending_stats (project_id, sync_attempted_at, sync_failed)
VALUES ($1, now(), true)
ON CONFLICT (project_id) DO UPDATE SET sync_attempted_at = EXCLUDED.sync_attempted_at, sync_failed = true;

-- name: ListTrendingProjects :many
SELECT sqlc.embed(p), sqlc.embed(s), h.week_start
FROM project_catalog p
JOIN project_trending_stats s ON s.project_id = p.id
JOIN LATERAL (
    SELECT week_start FROM project_star_history WHERE project_id = p.id ORDER BY week_start DESC LIMIT 1
) h ON true
WHERE NOT p.archived AND NOT p.disabled AND NOT p.is_fork
    AND p.visibility = 'public' AND p.synced_at IS NOT NULL
    AND s.calculated_at IS NOT NULL
ORDER BY p.id;

-- name: CountTrendingCandidates :one
SELECT count(*) FROM projects
WHERE NOT archived AND NOT disabled AND NOT is_fork AND visibility = 'public' AND synced_at IS NOT NULL;

-- name: GetTrendingProjectByGitHubID :one
SELECT * FROM project_catalog WHERE github_id = $1;
