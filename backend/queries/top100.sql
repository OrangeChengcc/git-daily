-- name: LatestTop100Snapshot :one
SELECT * FROM top100_snapshots
WHERE published_at IS NOT NULL
ORDER BY published_at DESC, id DESC
LIMIT 1;

-- name: ListTop100Entries :many
WITH page_entries AS MATERIALIZED (
    SELECT rank, project_id FROM top100_entries
    WHERE snapshot_id = $1
    ORDER BY rank
    LIMIT 20 OFFSET $2
)
SELECT e.rank, sqlc.embed(p)
FROM page_entries e
JOIN project_catalog p ON p.id = e.project_id
ORDER BY e.rank;

-- name: CreateTop100Snapshot :one
INSERT INTO top100_snapshots (source, project_count, fetched_at)
VALUES ($1, $2, $3)
RETURNING id;

-- name: ExistingTop100GitHubIDs :many
SELECT github_id FROM projects
WHERE github_id = ANY($1::bigint[]) AND synced_at IS NOT NULL AND stars IS NOT NULL;

-- name: InsertTop100Entry :one
INSERT INTO top100_entries (snapshot_id, rank, project_id)
SELECT sqlc.arg(snapshot_id), sqlc.arg(rank), p.id
FROM projects p WHERE p.github_id = sqlc.arg(github_id)
RETURNING project_id;

-- name: PublishTop100Snapshot :execrows
UPDATE top100_snapshots s SET published_at = now()
WHERE s.id = $1 AND s.published_at IS NULL AND s.project_count = 100
    AND (SELECT count(*) FROM top100_entries e WHERE e.snapshot_id = s.id) = s.project_count
    AND (SELECT min(rank) FROM top100_entries e WHERE e.snapshot_id = s.id) = 1
    AND (SELECT max(rank) FROM top100_entries e WHERE e.snapshot_id = s.id) = s.project_count;
