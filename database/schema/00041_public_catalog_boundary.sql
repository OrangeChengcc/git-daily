-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Serialize publication with visibility updates, including old in-flight workers.
-- +goose StatementBegin
CREATE FUNCTION require_public_project_content() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE allowed boolean;
BEGIN
 SELECT visibility='public' INTO allowed FROM projects WHERE id=NEW.project_id FOR SHARE;
 IF allowed IS DISTINCT FROM true THEN RETURN NULL; END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER public_readmes BEFORE INSERT OR UPDATE ON project_readmes FOR EACH ROW EXECUTE FUNCTION require_public_project_content();
CREATE TRIGGER public_renders BEFORE INSERT OR UPDATE ON project_readme_renders FOR EACH ROW EXECUTE FUNCTION require_public_project_content();
CREATE TRIGGER public_media BEFORE INSERT OR UPDATE ON project_readme_media FOR EACH ROW EXECUTE FUNCTION require_public_project_content();
CREATE TRIGGER public_search BEFORE INSERT OR UPDATE ON project_search_documents FOR EACH ROW EXECUTE FUNCTION require_public_project_content();

-- +goose StatementBegin
CREATE FUNCTION revoke_nonpublic_project_content() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE TRIGGER projects_visibility_boundary AFTER UPDATE OF visibility ON projects
 FOR EACH ROW EXECUTE FUNCTION revoke_nonpublic_project_content();
-- Run the same cleanup on historical private/internal/unknown rows.
UPDATE projects SET visibility=visibility WHERE visibility IS DISTINCT FROM 'public';

-- +goose Down
DROP TRIGGER projects_visibility_boundary ON projects;
DROP FUNCTION revoke_nonpublic_project_content();
DROP TRIGGER public_readmes ON project_readmes;
DROP TRIGGER public_renders ON project_readme_renders;
DROP TRIGGER public_media ON project_readme_media;
DROP TRIGGER public_search ON project_search_documents;
DROP FUNCTION require_public_project_content();
-- Revoked content is intentionally not restored by rollback.
