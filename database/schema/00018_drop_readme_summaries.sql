-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Project introductions already live independently in project_enrichments.
-- Deliberately avoid CASCADE so unexpected dependencies abort the migration.
DROP TABLE project_readme_summary_jobs;
DROP TABLE project_readme_summaries;

COMMENT ON TABLE project_readmes IS 'Current README Markdown snapshots; linked media is never downloaded here';

-- +goose Down
-- Only the retired schema is recreated. Recover historical AI data from backup.
CREATE TABLE project_readme_summaries (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    readme_hash text NOT NULL CHECK (readme_hash ~ '^[0-9a-f]{64}$'),
    summary text,
    status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'ready', 'failed')),
    model text,
    prompt_version text,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error text,
    generated_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE project_readme_summary_jobs (
    id bigserial PRIMARY KEY,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    readme_hash text NOT NULL CHECK (readme_hash ~ '^[0-9a-f]{64}$'),
    status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'succeeded', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    locked_at timestamptz,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    UNIQUE (project_id, readme_hash)
);

CREATE INDEX project_readme_summary_jobs_due_idx
    ON project_readme_summary_jobs (available_at, id)
    WHERE status IN ('pending', 'failed');

COMMENT ON TABLE project_readmes IS 'Current README text snapshots used as the source for AI summaries; linked media is never downloaded here';
COMMENT ON TABLE project_readme_summary_jobs IS 'Idempotent, retryable AI summary work items';
