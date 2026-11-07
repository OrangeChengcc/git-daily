-- +goose Up
SET LOCAL lock_timeout = '5s';
LOCK TABLE top100_snapshots, top100_entries IN ACCESS EXCLUSIVE MODE;

ALTER TABLE top100_entries ADD COLUMN fetched_at timestamptz;
UPDATE top100_entries e SET fetched_at = s.fetched_at
FROM top100_snapshots s WHERE s.id = e.snapshot_id;

-- Keep only the current published board, including its original acquisition time.
DELETE FROM top100_entries
WHERE snapshot_id IS DISTINCT FROM (
    SELECT id FROM top100_snapshots WHERE published_at IS NOT NULL
    ORDER BY published_at DESC, id DESC LIMIT 1
);

ALTER TABLE top100_entries DROP COLUMN snapshot_id;
ALTER TABLE top100_entries
    ALTER COLUMN fetched_at SET NOT NULL,
    ADD PRIMARY KEY (rank),
    ADD UNIQUE (project_id);
DROP INDEX top100_entries_project_idx;
DROP TABLE top100_snapshots;

COMMENT ON TABLE top100_entries IS 'Current GitHub global Top100; atomically replaced every seven days, without ranking history';
COMMENT ON COLUMN top100_entries.rank IS 'Fixed position 1 through 100; project metadata updates do not change the rank';
COMMENT ON COLUMN top100_entries.project_id IS 'Stable projects.id; displayed metadata is read from the current project catalog';
COMMENT ON COLUMN top100_entries.fetched_at IS 'Ranking acquisition time, identical for all entries in the current board';

-- +goose Down
SET LOCAL lock_timeout = '5s';
LOCK TABLE top100_entries IN ACCESS EXCLUSIVE MODE;

-- Only the current board can be restored; discarded history requires a backup.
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
INSERT INTO top100_snapshots(source, project_count, fetched_at, published_at)
SELECT 'github_search_stars_global_v1', count(*)::smallint, max(fetched_at), now()
FROM top100_entries HAVING count(*) > 0;

ALTER TABLE top100_entries ADD COLUMN snapshot_id bigint REFERENCES top100_snapshots(id) ON DELETE CASCADE;
UPDATE top100_entries SET snapshot_id = (SELECT id FROM top100_snapshots);
ALTER TABLE top100_entries
    DROP CONSTRAINT top100_entries_pkey,
    DROP CONSTRAINT top100_entries_project_id_key,
    ALTER COLUMN snapshot_id SET NOT NULL,
    ADD PRIMARY KEY (snapshot_id, rank),
    ADD UNIQUE (snapshot_id, project_id),
    DROP COLUMN fetched_at;
CREATE INDEX top100_entries_project_idx ON top100_entries(project_id);
