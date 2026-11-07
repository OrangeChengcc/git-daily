-- +goose Up
SET LOCAL lock_timeout = '5s';
-- Existing projects are reconciled weekly by the description worker. Keep the
-- INSERT path immediate, and keep an explicit clearing of description useful;
-- routine GitHub metadata updates no longer enqueue a model call immediately.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schedule_project_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO project_tasks(project_id,task_type,status,next_run_at)
  VALUES(NEW.id,'metadata','pending',now()),(NEW.id,'readme','pending',now()),
        (NEW.id,'description','ready',NULL),(NEW.id,'search','ready',NULL);
  IF NEW.synced_at IS NOT NULL AND btrim(NEW.description)='' THEN
   PERFORM request_project_task(NEW.id,'description',now());
  END IF;
 END IF;
 IF TG_OP='UPDATE' AND btrim(NEW.description)<>'' AND NEW.description IS DISTINCT FROM OLD.description THEN
  UPDATE project_tasks SET status='ready',next_run_at=NULL,lease_until=NULL,claim_token=claim_token+1,
   failure_count=0,last_error=NULL,last_result='ready',last_succeeded_at=now(),updated_at=now()
   WHERE project_id=NEW.id AND task_type='description';
 ELSIF NEW.synced_at IS NOT NULL AND
   (TG_OP='INSERT' OR OLD.synced_at IS NULL OR
    (btrim(NEW.description)='' AND NEW.description IS DISTINCT FROM OLD.description)) THEN
  PERFORM request_project_task(NEW.id,'description',now());
 END IF;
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
-- Restore the pre-weekly behavior: source metadata changes immediately request
-- empty descriptions. Search remains governed by the preceding migration.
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
 IF NEW.disabled OR NEW.archived THEN
  UPDATE project_tasks SET status='skipped',next_run_at=NULL,lease_until=NULL,claim_token=claim_token+1,
   last_result='excluded',updated_at=now() WHERE project_id=NEW.id AND task_type='search' AND status<>'skipped';
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
