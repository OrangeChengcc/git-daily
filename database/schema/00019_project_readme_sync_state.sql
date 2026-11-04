-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE project_readme_sync_state (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    next_check_at timestamptz NOT NULL DEFAULT now(),
    last_checked_at timestamptz,
    failure_count integer NOT NULL DEFAULT 0 CHECK (failure_count >= 0)
);

CREATE INDEX project_readme_sync_state_due_idx
    ON project_readme_sync_state (next_check_at, project_id);

COMMENT ON TABLE project_readme_sync_state IS 'README check schedule and retry state, independent of GitHub metadata and successful README snapshots';
COMMENT ON COLUMN project_readme_sync_state.next_check_at IS 'Next scheduled README check; defaults to immediately due for a new state';
COMMENT ON COLUMN project_readme_sync_state.last_checked_at IS 'Last successful README check, including checks with unchanged content; NULL before the first success';
COMMENT ON COLUMN project_readme_sync_state.failure_count IS 'Consecutive failed README checks; reset to zero after success';

-- +goose Down
DROP TABLE project_readme_sync_state;
