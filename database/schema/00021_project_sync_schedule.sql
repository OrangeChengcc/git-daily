-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE project_sync_state (
 project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
 next_check_at timestamptz NOT NULL DEFAULT now(),
 last_checked_at timestamptz,
 last_attempted_at timestamptz,
 failure_count integer NOT NULL DEFAULT 0 CHECK(failure_count >= 0)
);
CREATE INDEX project_sync_state_due_idx ON project_sync_state(next_check_at,project_id);
INSERT INTO project_sync_state(project_id,next_check_at,last_checked_at,last_attempted_at,failure_count)
SELECT id,
 CASE WHEN synced_at IS NULL OR sync_failed THEN now()
 ELSE now()+((hashtextextended(id,1) & 2147483647)%86400)*interval '1 second' END,
 synced_at,sync_attempted_at,CASE WHEN sync_failed THEN 1 ELSE 0 END
FROM projects;

CREATE TABLE project_sync_control (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 paused_until timestamptz
);
INSERT INTO project_sync_control(singleton) VALUES(true);
-- +goose StatementBegin
CREATE FUNCTION schedule_new_project_metadata() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO project_sync_state(project_id) VALUES(NEW.id) ON CONFLICT DO NOTHING;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER projects_schedule_metadata AFTER INSERT ON projects
FOR EACH ROW EXECUTE FUNCTION schedule_new_project_metadata();
COMMENT ON TABLE project_sync_state IS 'Daily GitHub metadata checks and independent failure retry schedule';

-- +goose Down
DROP TRIGGER projects_schedule_metadata ON projects;
DROP FUNCTION schedule_new_project_metadata();
DROP TABLE project_sync_control;
DROP TABLE project_sync_state;
