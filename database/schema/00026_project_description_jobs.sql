-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The enrichment row is also the single outstanding description job for a
-- project. Generation provenance is intentionally omitted: descriptions are
-- filled once while empty, and existing curated text is never overwritten.
ALTER TABLE project_enrichments
    DROP COLUMN generated_at,
    DROP COLUMN generator_version,
    DROP COLUMN source_hash;

ALTER TABLE project_enrichments
    ALTER COLUMN description SET DEFAULT '',
    ADD COLUMN status text NOT NULL DEFAULT 'ready'
        CHECK (status IN ('pending', 'processing', 'ready', 'failed', 'skipped')),
    ADD COLUMN attempts integer NOT NULL DEFAULT 0
        CHECK (attempts >= 0),
    ADD COLUMN available_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN locked_at timestamptz,
    ADD COLUMN last_error text,
    ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();

-- Existing rows with no introduction become work items after the merge.
UPDATE project_enrichments
SET status = 'pending'
WHERE btrim(description) = '';

CREATE INDEX project_enrichments_due_idx
    ON project_enrichments (available_at, project_id)
    WHERE status IN ('pending', 'failed');

COMMENT ON TABLE project_enrichments IS 'Application-owned short introduction and its single pending generation task';
COMMENT ON COLUMN project_enrichments.status IS 'Description task state; ready also covers manually curated descriptions';

-- +goose Down
DROP INDEX project_enrichments_due_idx;
ALTER TABLE project_enrichments
    DROP COLUMN created_at,
    DROP COLUMN last_error,
    DROP COLUMN locked_at,
    DROP COLUMN available_at,
    DROP COLUMN attempts,
    DROP COLUMN status,
    ALTER COLUMN description DROP DEFAULT,
    ADD COLUMN generated_at timestamptz,
    ADD COLUMN generator_version text,
    ADD COLUMN source_hash text CHECK (source_hash IS NULL OR source_hash ~ '^[0-9a-f]{64}$');
