-- +goose Up
SET LOCAL lock_timeout = '5s';
LOCK TABLE projects, project_enrichments, project_tasks IN ACCESS EXCLUSIVE MODE;

-- Disable publication triggers while copying existing content. Moving storage
-- must not request regeneration or change any task's schedule/lease.
DROP TRIGGER projects_schedule_tasks ON projects;
DROP TRIGGER enrichments_schedule_tasks ON project_enrichments;
ALTER TABLE projects ADD COLUMN description text NOT NULL DEFAULT '';
UPDATE projects p SET description=e.description FROM project_enrichments e WHERE e.project_id=p.id;
CREATE OR REPLACE VIEW project_catalog AS SELECT p.* FROM projects p;
DROP TABLE project_enrichments;
COMMENT ON COLUMN projects.description IS 'Application-owned short introduction; GitHub synchronization never overwrites it';
COMMENT ON VIEW project_catalog IS 'Compatibility read view over projects, including its application-owned introduction';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION request_project_task(p_id text,p_type text,p_due timestamptz) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
 IF p_type='description' AND EXISTS(SELECT 1 FROM projects WHERE id=p_id AND btrim(description)<>'') THEN RETURN; END IF;
 INSERT INTO project_tasks(project_id,task_type,status,next_run_at,requested_seq)
 VALUES(p_id,p_type,'pending',p_due,1)
 ON CONFLICT(project_id,task_type) DO UPDATE SET
 status=CASE WHEN project_tasks.status='processing' THEN 'processing' ELSE 'pending' END,
 next_run_at=LEAST(project_tasks.next_run_at,EXCLUDED.next_run_at),
 requested_seq=project_tasks.requested_seq+1,updated_at=now();
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schedule_project_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO project_tasks(project_id,task_type,status,next_run_at)
  VALUES(NEW.id,'metadata','pending',now()),(NEW.id,'readme','pending',now()),
        (NEW.id,'description','ready',NULL),(NEW.id,'search','ready',NULL);
 END IF;
 IF btrim(NEW.description)<>'' THEN
  IF TG_OP='INSERT' OR NEW.description IS DISTINCT FROM OLD.description THEN
   UPDATE project_tasks SET status='ready',next_run_at=NULL,lease_until=NULL,claim_token=claim_token+1,
    failure_count=0,last_error=NULL,last_result='ready',last_succeeded_at=now(),updated_at=now()
    WHERE project_id=NEW.id AND task_type='description';
  END IF;
 ELSIF NEW.synced_at IS NOT NULL THEN
  IF TG_OP='INSERT' OR ROW(NEW.github_name,NEW.github_description,NEW.topics,NEW.synced_at IS NULL,NEW.description)
   IS DISTINCT FROM ROW(OLD.github_name,OLD.github_description,OLD.topics,OLD.synced_at IS NULL,OLD.description) THEN
   PERFORM request_project_task(NEW.id,'description',now());
  END IF;
 END IF;
 IF TG_OP='INSERT' OR ROW(NEW.github_name,NEW.github_full_name,NEW.github_description,NEW.language,NEW.topics,NEW.disabled,NEW.archived,NEW.description)
  IS DISTINCT FROM ROW(OLD.github_name,OLD.github_full_name,OLD.github_description,OLD.language,OLD.topics,OLD.disabled,OLD.archived,OLD.description) THEN
  IF NOT NEW.disabled AND NOT NEW.archived THEN
   PERFORM request_project_task(NEW.id,'search',now()+interval '30 seconds');
  ELSE
   UPDATE project_tasks SET status='skipped',next_run_at=NULL,lease_until=NULL,claim_token=claim_token+1,
    last_result='excluded',updated_at=now() WHERE project_id=NEW.id AND task_type='search';
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER projects_schedule_tasks AFTER INSERT OR UPDATE ON projects FOR EACH ROW EXECUTE FUNCTION schedule_project_tasks();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schedule_project_content_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE p_id text;
BEGIN
 p_id:=COALESCE(NEW.project_id,OLD.project_id);
 IF TG_OP='UPDATE' AND NEW.content_hash IS NOT DISTINCT FROM OLD.content_hash THEN RETURN NEW; END IF;
 IF EXISTS(SELECT 1 FROM projects WHERE id=p_id AND NOT archived AND NOT disabled) THEN
  PERFORM request_project_task(p_id,'search',now()+interval '30 seconds');
 END IF;
 RETURN COALESCE(NEW,OLD);
END;
$$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout = '5s';
LOCK TABLE projects, project_tasks IN ACCESS EXCLUSIVE MODE;
DROP TRIGGER projects_schedule_tasks ON projects;
CREATE TABLE project_enrichments (
 project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
 description text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
-- Only description was retained by Up. Restore current content, with new
-- timestamps; exact original enrichment rows/timestamps require the backup.
INSERT INTO project_enrichments(project_id,description) SELECT id,description FROM projects;
DROP VIEW project_catalog;
ALTER TABLE projects DROP COLUMN description;
CREATE VIEW project_catalog AS SELECT p.*,COALESCE(e.description,'')::text AS description
 FROM projects p LEFT JOIN project_enrichments e ON e.project_id=p.id;
COMMENT ON VIEW project_catalog IS 'Project read model with an optional application-owned introduction';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION request_project_task(p_id text,p_type text,p_due timestamptz) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
 IF p_type='description' AND EXISTS(SELECT 1 FROM project_enrichments WHERE project_id=p_id AND btrim(description)<>'') THEN RETURN; END IF;
 INSERT INTO project_tasks(project_id,task_type,status,next_run_at,requested_seq)
 VALUES(p_id,p_type,'pending',p_due,1)
 ON CONFLICT(project_id,task_type) DO UPDATE SET
 status=CASE WHEN project_tasks.status='processing' THEN 'processing' ELSE 'pending' END,
 next_run_at=LEAST(project_tasks.next_run_at,EXCLUDED.next_run_at),
 requested_seq=project_tasks.requested_seq+1,updated_at=now();
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schedule_project_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO project_tasks(project_id,task_type,status,next_run_at)
  VALUES(NEW.id,'metadata','pending',now()),(NEW.id,'readme','pending',now()),
        (NEW.id,'description','ready',NULL),(NEW.id,'search','ready',NULL);
 END IF;
 IF NEW.synced_at IS NOT NULL AND NOT EXISTS(SELECT 1 FROM project_enrichments WHERE project_id=NEW.id AND btrim(description)<>'') THEN
  IF TG_OP='INSERT' OR ROW(NEW.github_name,NEW.github_description,NEW.topics,NEW.synced_at IS NULL)
   IS DISTINCT FROM ROW(OLD.github_name,OLD.github_description,OLD.topics,OLD.synced_at IS NULL) THEN
   PERFORM request_project_task(NEW.id,'description',now());
  END IF;
 END IF;
 IF TG_OP='INSERT' OR ROW(NEW.github_name,NEW.github_full_name,NEW.github_description,NEW.language,NEW.topics,NEW.disabled,NEW.archived)
  IS DISTINCT FROM ROW(OLD.github_name,OLD.github_full_name,OLD.github_description,OLD.language,OLD.topics,OLD.disabled,OLD.archived) THEN
  IF NOT NEW.disabled AND NOT NEW.archived THEN
   PERFORM request_project_task(NEW.id,'search',now()+interval '30 seconds');
  ELSE
   UPDATE project_tasks SET status='skipped',next_run_at=NULL,lease_until=NULL,claim_token=claim_token+1,
    last_result='excluded',updated_at=now() WHERE project_id=NEW.id AND task_type='search';
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schedule_project_content_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE p_id text;
BEGIN
 p_id:=COALESCE(NEW.project_id,OLD.project_id);
 IF TG_TABLE_NAME='project_readmes' THEN
  IF TG_OP='UPDATE' AND NEW.content_hash IS NOT DISTINCT FROM OLD.content_hash THEN RETURN NEW; END IF;
 ELSE
  IF TG_OP='UPDATE' AND NEW.description IS NOT DISTINCT FROM OLD.description THEN RETURN NEW; END IF;
  IF TG_OP<>'DELETE' AND btrim(COALESCE(NEW.description,''))<>'' THEN
   UPDATE project_tasks SET status='ready',next_run_at=NULL,lease_until=NULL,claim_token=claim_token+1,
    failure_count=0,last_error=NULL,last_result='ready',last_succeeded_at=now(),updated_at=now()
    WHERE project_id=p_id AND task_type='description';
  END IF;
  IF btrim(COALESCE(NEW.description,''))='' AND EXISTS(SELECT 1 FROM projects WHERE id=p_id AND synced_at IS NOT NULL) THEN
   PERFORM request_project_task(p_id,'description',now());
  END IF;
 END IF;
 IF EXISTS(SELECT 1 FROM projects WHERE id=p_id AND NOT archived AND NOT disabled) THEN
  PERFORM request_project_task(p_id,'search',now()+interval '30 seconds');
 END IF;
 RETURN COALESCE(NEW,OLD);
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER projects_schedule_tasks AFTER INSERT OR UPDATE ON projects FOR EACH ROW EXECUTE FUNCTION schedule_project_tasks();
CREATE TRIGGER enrichments_schedule_tasks AFTER INSERT OR UPDATE OR DELETE ON project_enrichments FOR EACH ROW EXECUTE FUNCTION schedule_project_content_tasks();
