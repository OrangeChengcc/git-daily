-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Rankings now live in Redis. Export the current board before this migration
-- when preserving its order and acquisition time during deployment.
DROP TABLE top100_entries;

-- +goose Down
-- Structure only; restoring ranking data requires a pre-migration backup.
CREATE TABLE top100_entries (
    rank smallint PRIMARY KEY CHECK (rank BETWEEN 1 AND 100),
    project_id text NOT NULL UNIQUE REFERENCES projects(id) ON DELETE RESTRICT,
    fetched_at timestamptz NOT NULL
);
COMMENT ON TABLE top100_entries IS 'Current GitHub global Top100; atomically replaced every seven days, without ranking history';
COMMENT ON COLUMN top100_entries.rank IS 'Fixed position 1 through 100; project metadata updates do not change the rank';
COMMENT ON COLUMN top100_entries.project_id IS 'Stable projects.id; displayed metadata is read from the current project catalog';
COMMENT ON COLUMN top100_entries.fetched_at IS 'Ranking acquisition time, identical for all entries in the current board';
