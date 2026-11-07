-- +goose Up
SET LOCAL lock_timeout = '5s';
-- Daily content-hash reconciliation is the only automatic search enqueue path.
-- Existing documents, queued requests and active leases are preserved.
DROP TRIGGER readmes_schedule_search ON project_readmes;
DROP FUNCTION schedule_project_content_tasks();
DROP TRIGGER readme_outcome_schedule_search ON project_tasks;
DROP FUNCTION schedule_readme_outcome_search();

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
 -- Excluded projects are never indexed. Restored projects wait for the next scan.
 IF NEW.disabled OR NEW.archived THEN
  UPDATE project_tasks SET status='skipped',next_run_at=NULL,lease_until=NULL,claim_token=claim_token+1,
   last_result='excluded',updated_at=now() WHERE project_id=NEW.id AND task_type='search' AND status<>'skipped';
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout = '5s';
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
 IF TG_OP='UPDATE' AND NEW.content_hash IS NOT DISTINCT FROM OLD.content_hash THEN RETURN NEW; END IF;
 IF EXISTS(SELECT 1 FROM projects WHERE id=p_id AND NOT archived AND NOT disabled) THEN
  PERFORM request_project_task(p_id,'search',now()+interval '30 seconds');
 END IF;
 RETURN COALESCE(NEW,OLD);
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER readmes_schedule_search AFTER INSERT OR UPDATE OR DELETE ON project_readmes
 FOR EACH ROW EXECUTE FUNCTION schedule_project_content_tasks();

-- +goose StatementBegin
CREATE FUNCTION schedule_readme_outcome_search() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.task_type='readme' AND (NEW.last_result='missing') IS DISTINCT FROM (OLD.last_result='missing')
 AND EXISTS(SELECT 1 FROM projects WHERE id=NEW.project_id AND NOT archived AND NOT disabled) THEN
  PERFORM request_project_task(NEW.project_id,'search',now()+interval '30 seconds');
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER readme_outcome_schedule_search AFTER UPDATE OF last_result ON project_tasks
 FOR EACH ROW WHEN (NEW.task_type='readme') EXECUTE FUNCTION schedule_readme_outcome_search();
