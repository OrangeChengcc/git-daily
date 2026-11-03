-- +goose Up
CREATE TABLE top100_snapshots (
    id bigserial PRIMARY KEY,
    source text NOT NULL CHECK (btrim(source) <> ''),
    project_count smallint NOT NULL CHECK (project_count BETWEEN 0 AND 100),
    fetched_at timestamptz NOT NULL,
    published_at timestamptz,
    CHECK (published_at IS NULL OR project_count > 0)
);

CREATE INDEX top100_snapshots_published_idx
    ON top100_snapshots (published_at DESC, id DESC)
    WHERE published_at IS NOT NULL;

CREATE TABLE top100_entries (
    snapshot_id bigint NOT NULL REFERENCES top100_snapshots(id) ON DELETE CASCADE,
    rank smallint NOT NULL CHECK (rank BETWEEN 1 AND 100),
    project_id text NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    PRIMARY KEY (snapshot_id, rank),
    UNIQUE (snapshot_id, project_id)
);

CREATE INDEX top100_entries_project_idx ON top100_entries (project_id);

COMMENT ON TABLE top100_snapshots IS 'Weekly Top100 ranking snapshots; only published snapshots are visible to readers';
COMMENT ON COLUMN top100_snapshots.source IS 'Ranking provider or acquisition method; no project metadata is copied into the snapshot';
COMMENT ON COLUMN top100_snapshots.project_count IS 'Actual number of entries; the publisher validates count and contiguous ranks in the publishing transaction';
COMMENT ON COLUMN top100_snapshots.fetched_at IS 'Time this ranking was acquired from its source';
COMMENT ON COLUMN top100_snapshots.published_at IS 'NULL while unpublished; latest published_at, then id identifies the current board';
COMMENT ON TABLE top100_entries IS 'Fixed ranks referring to stable project IDs; all displayed project information is read from the current project catalog';
COMMENT ON COLUMN top100_entries.rank IS 'Position in this snapshot, 1 through 100; metadata or Star updates do not change the rank';
COMMENT ON COLUMN top100_entries.project_id IS 'Stable projects.id; deletion is restricted to preserve ranking history';

-- +goose Down
DROP TABLE top100_entries;
DROP TABLE top100_snapshots;
