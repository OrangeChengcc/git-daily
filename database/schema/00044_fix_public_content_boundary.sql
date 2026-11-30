-- +goose Up
SET LOCAL lock_timeout = '5s';

-- 00042 removed project_readme_media; the visibility cleanup must not reference it.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION revoke_nonpublic_project_content() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.visibility IS DISTINCT FROM 'public' THEN
  DELETE FROM project_search_documents WHERE project_id=NEW.id;
  DELETE FROM project_readme_renders WHERE project_id=NEW.id;
  DELETE FROM project_readmes WHERE project_id=NEW.id;
  DELETE FROM user_favorites WHERE project_id=NEW.id;
  UPDATE project_tasks SET status='skipped',next_run_at=NULL,lease_until=NULL,
   claim_token=claim_token+1,last_result='nonpublic',updated_at=now()
   WHERE project_id=NEW.id AND task_type<>'metadata';
 ELSIF OLD.visibility IS DISTINCT FROM 'public' THEN
  PERFORM request_project_task(NEW.id,'readme',now());
  PERFORM request_project_task(NEW.id,'description',now());
  PERFORM request_project_task(NEW.id,'search',now());
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout = '5s';

-- Restore the pre-fix definition for migration symmetry; 00042 Down recreates
-- the media table and trigger when rolling back below this version.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION revoke_nonpublic_project_content() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.visibility IS DISTINCT FROM 'public' THEN
  DELETE FROM project_search_documents WHERE project_id=NEW.id;
  DELETE FROM project_readme_media WHERE project_id=NEW.id;
  DELETE FROM project_readme_renders WHERE project_id=NEW.id;
  DELETE FROM project_readmes WHERE project_id=NEW.id;
  DELETE FROM user_favorites WHERE project_id=NEW.id;
  UPDATE project_tasks SET status='skipped',next_run_at=NULL,lease_until=NULL,
   claim_token=claim_token+1,last_result='nonpublic',updated_at=now()
   WHERE project_id=NEW.id AND task_type<>'metadata';
 ELSIF OLD.visibility IS DISTINCT FROM 'public' THEN
  PERFORM request_project_task(NEW.id,'readme',now());
  PERFORM request_project_task(NEW.id,'description',now());
  PERFORM request_project_task(NEW.id,'search',now());
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
