-- name: ListActiveSearchInspirations :many
SELECT id, label, search_query, lane, position, is_highlighted
FROM search_inspirations
WHERE is_enabled
  AND (starts_at IS NULL OR starts_at <= now())
  AND (ends_at IS NULL OR ends_at > now())
ORDER BY lane, position, id;

-- name: ListSearchInspirations :many
SELECT * FROM search_inspirations ORDER BY lane, position, id;

-- name: CreateSearchInspiration :one
INSERT INTO search_inspirations (
    slug, label, search_query, lane, position, is_highlighted, is_enabled, starts_at, ends_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: UpdateSearchInspiration :one
UPDATE search_inspirations
SET slug = $2, label = $3, search_query = $4, lane = $5, position = $6,
    is_highlighted = $7, is_enabled = $8, starts_at = $9, ends_at = $10,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteSearchInspiration :execrows
DELETE FROM search_inspirations WHERE id = $1;
