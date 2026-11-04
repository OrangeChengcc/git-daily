-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE project_readme_sync_state ADD COLUMN status text NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'ready', 'missing', 'failed'));

UPDATE project_readme_sync_state s SET status = 'ready'
WHERE EXISTS (SELECT 1 FROM project_readmes r WHERE r.project_id = s.project_id);

-- Existing snapshots are spread deterministically across the next seven days.
-- New/unfetched projects are immediately due. Do not reset an existing schedule.
INSERT INTO project_readme_sync_state (project_id, next_check_at, last_checked_at, status)
SELECT p.id,
       CASE WHEN r.project_id IS NULL THEN now()
            ELSE now() + ((hashtextextended(p.id, 0) & 2147483647) % 604800) * interval '1 second' END,
       r.fetched_at,
       CASE WHEN r.project_id IS NULL THEN 'pending' ELSE 'ready' END
FROM projects p LEFT JOIN project_readmes r ON r.project_id = p.id
ON CONFLICT (project_id) DO NOTHING;

CREATE TABLE readme_sync_control (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    paused_until timestamptz
);
INSERT INTO readme_sync_control(singleton) VALUES(true);

-- All import paths (manual, favorites and Trending) get an initial task.
-- +goose StatementBegin
CREATE FUNCTION schedule_new_project_readme() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO project_readme_sync_state(project_id) VALUES(NEW.id)
    ON CONFLICT (project_id) DO NOTHING;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER projects_schedule_readme AFTER INSERT ON projects
FOR EACH ROW EXECUTE FUNCTION schedule_new_project_readme();

COMMENT ON TABLE readme_sync_control IS 'Shared GitHub README rate-limit pause, persisted across worker restarts';

-- +goose Down
DROP TRIGGER projects_schedule_readme ON projects;
DROP FUNCTION schedule_new_project_readme();
DROP TABLE readme_sync_control;
ALTER TABLE project_readme_sync_state DROP COLUMN status;
