-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE project_tasks (
 project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
 task_type text NOT NULL CHECK(task_type IN ('metadata','readme','description','search')),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','processing','ready','failed','skipped')),
 next_run_at timestamptz,
 failure_count integer NOT NULL DEFAULT 0 CHECK(failure_count>=0),
 last_attempted_at timestamptz,
 last_succeeded_at timestamptz,
 last_error text,
 last_result text,
 lease_until timestamptz,
 claim_token bigint NOT NULL DEFAULT 0 CHECK(claim_token>=0),
 requested_seq bigint NOT NULL DEFAULT 0 CHECK(requested_seq>=0),
 claimed_seq bigint NOT NULL DEFAULT 0 CHECK(claimed_seq>=0),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(project_id,task_type)
);
CREATE INDEX project_tasks_due_idx ON project_tasks(task_type,next_run_at,project_id) WHERE next_run_at IS NOT NULL AND status<>'processing';
CREATE INDEX project_tasks_lease_idx ON project_tasks(task_type,lease_until) WHERE status='processing';

INSERT INTO project_tasks(project_id,task_type,status,next_run_at,failure_count,last_attempted_at,last_succeeded_at)
SELECT project_id,'metadata',CASE WHEN failure_count>0 THEN 'failed' WHEN last_checked_at IS NULL THEN 'pending' ELSE 'ready' END,
 next_check_at,failure_count,last_attempted_at,last_checked_at FROM project_sync_state;
INSERT INTO project_tasks(project_id,task_type,status,next_run_at,failure_count,last_succeeded_at,last_result)
SELECT project_id,'readme',CASE WHEN failure_count>0 THEN 'failed' WHEN status='missing' THEN 'ready' ELSE status END,
 next_check_at,failure_count,last_checked_at,status FROM project_readme_sync_state;
INSERT INTO project_tasks(project_id,task_type,status,next_run_at,failure_count,last_attempted_at,last_succeeded_at,last_error,created_at,updated_at)
SELECT p.id,'description',CASE WHEN btrim(COALESCE(e.description,''))<>'' THEN 'ready'
 WHEN e.status='failed' THEN 'failed' WHEN e.status='skipped' THEN 'skipped'
 WHEN p.synced_at IS NULL THEN 'ready' ELSE 'pending' END,
 CASE WHEN btrim(COALESCE(e.description,''))='' AND p.synced_at IS NOT NULL AND COALESCE(e.status,'pending')<>'skipped'
 THEN COALESCE(e.available_at,now()) END,
 CASE WHEN btrim(COALESCE(e.description,''))<>'' THEN 0 ELSE COALESCE(e.attempts,0) END,e.locked_at,CASE WHEN btrim(COALESCE(e.description,''))<>'' THEN e.updated_at END,
 e.last_error,COALESCE(e.created_at,now()),COALESCE(e.updated_at,now())
FROM projects p LEFT JOIN project_enrichments e ON e.project_id=p.id;
-- Keep each project's latest unsatisfied request; successful historical jobs
-- are not copied. Canonical documents and vectors are retained unchanged.
INSERT INTO project_tasks(project_id,task_type,status,next_run_at,failure_count,last_succeeded_at,last_error)
SELECT p.id,'search',CASE WHEN p.disabled OR p.archived THEN 'skipped'
 WHEN j.status='failed' THEN 'failed' WHEN j.project_id IS NOT NULL OR d.embedding IS NULL THEN 'pending' ELSE 'ready' END,
 CASE WHEN NOT p.disabled AND NOT p.archived AND (j.project_id IS NOT NULL OR d.embedding IS NULL)
 THEN COALESCE(j.available_at,now()) END,
 COALESCE(j.attempts,0),d.indexed_at,j.last_error
FROM projects p LEFT JOIN project_search_documents d ON d.project_id=p.id
LEFT JOIN LATERAL (SELECT * FROM project_search_index_jobs j WHERE j.project_id=p.id
 AND j.status<>'succeeded' ORDER BY j.created_at DESC,j.id DESC LIMIT 1) j ON true;

DROP TRIGGER projects_schedule_metadata ON projects;
DROP TRIGGER projects_schedule_readme ON projects;
DROP FUNCTION schedule_new_project_metadata();
DROP FUNCTION schedule_new_project_readme();
DROP TABLE project_sync_state;
DROP TABLE project_readme_sync_state;
DROP TABLE project_search_index_jobs;
ALTER TABLE project_enrichments DROP COLUMN status,DROP COLUMN attempts,DROP COLUMN available_at,
 DROP COLUMN locked_at,DROP COLUMN last_error;

-- The queue function is used by triggers and explicit manual requests. A
-- processing lease is never reset; the new request is remembered until finish.
-- +goose StatementBegin
CREATE FUNCTION request_project_task(p_id text,p_type text,p_due timestamptz) RETURNS void LANGUAGE plpgsql AS $$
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
CREATE FUNCTION schedule_project_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE TRIGGER projects_schedule_tasks AFTER INSERT OR UPDATE ON projects FOR EACH ROW EXECUTE FUNCTION schedule_project_tasks();

-- +goose StatementBegin
CREATE FUNCTION schedule_project_content_tasks() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE TRIGGER readmes_schedule_search AFTER INSERT OR UPDATE OR DELETE ON project_readmes FOR EACH ROW EXECUTE FUNCTION schedule_project_content_tasks();
CREATE TRIGGER enrichments_schedule_tasks AFTER INSERT OR UPDATE OR DELETE ON project_enrichments FOR EACH ROW EXECUTE FUNCTION schedule_project_content_tasks();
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
COMMENT ON TABLE project_tasks IS 'One durable current task per project and kind; fenced leases, coalesced requests and independent schedules';
COMMENT ON COLUMN project_tasks.last_result IS 'Last business outcome, including missing README; independent of transient execution failure';

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TRIGGER readme_outcome_schedule_search ON project_tasks;
DROP FUNCTION schedule_readme_outcome_search();
DROP TRIGGER projects_schedule_tasks ON projects;
DROP TRIGGER readmes_schedule_search ON project_readmes;
DROP TRIGGER enrichments_schedule_tasks ON project_enrichments;
DROP FUNCTION schedule_project_tasks();
DROP FUNCTION schedule_project_content_tasks();
DROP FUNCTION request_project_task(text,text,timestamptz);
CREATE TABLE project_sync_state (
 project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
 next_check_at timestamptz NOT NULL DEFAULT now(),last_checked_at timestamptz,last_attempted_at timestamptz,
 failure_count integer NOT NULL DEFAULT 0 CHECK(failure_count>=0)
);
CREATE INDEX project_sync_state_due_idx ON project_sync_state(next_check_at,project_id);
INSERT INTO project_sync_state SELECT project_id,COALESCE(next_run_at,now()),last_succeeded_at,last_attempted_at,failure_count FROM project_tasks WHERE task_type='metadata';
CREATE TABLE project_readme_sync_state (
 project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
 next_check_at timestamptz NOT NULL DEFAULT now(),last_checked_at timestamptz,
 failure_count integer NOT NULL DEFAULT 0 CHECK(failure_count>=0),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','ready','missing','failed'))
);
CREATE INDEX project_readme_sync_state_due_idx ON project_readme_sync_state(next_check_at,project_id);
INSERT INTO project_readme_sync_state SELECT project_id,COALESCE(next_run_at,now()),last_succeeded_at,failure_count,
 CASE WHEN last_result='missing' THEN 'missing' WHEN status IN ('pending','failed') THEN status
 WHEN last_succeeded_at IS NOT NULL THEN 'ready' ELSE 'pending' END FROM project_tasks WHERE task_type='readme';
ALTER TABLE project_enrichments ADD COLUMN status text NOT NULL DEFAULT 'ready' CHECK(status IN ('pending','processing','ready','failed','skipped')),
 ADD COLUMN attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0),ADD COLUMN available_at timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN locked_at timestamptz,ADD COLUMN last_error text;
UPDATE project_enrichments e SET status=CASE WHEN t.status='processing' THEN 'pending' ELSE t.status END,
 attempts=t.failure_count,available_at=COALESCE(t.next_run_at,now()),last_error=t.last_error
 FROM project_tasks t WHERE t.project_id=e.project_id AND t.task_type='description';
CREATE INDEX project_enrichments_due_idx ON project_enrichments(available_at,project_id) WHERE status IN ('pending','failed');
CREATE TABLE project_search_index_jobs (
 id bigserial PRIMARY KEY,project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
 content_hash text NOT NULL CHECK(content_hash ~ '^[0-9a-f]{64}$'),embedding_model text NOT NULL,
 pipeline_version text NOT NULL DEFAULT 'search-v1',status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','processing','succeeded','failed')),
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0),available_at timestamptz NOT NULL DEFAULT now(),locked_at timestamptz,
 last_error text,created_at timestamptz NOT NULL DEFAULT now(),finished_at timestamptz,search_text text NOT NULL DEFAULT '',
 UNIQUE(project_id,content_hash,embedding_model,pipeline_version)
);
CREATE INDEX project_search_index_jobs_due_idx ON project_search_index_jobs(available_at,id) WHERE status IN ('pending','failed');
CREATE INDEX project_search_index_jobs_project_idx ON project_search_index_jobs(project_id,created_at DESC);
CREATE INDEX project_search_index_jobs_processing_idx ON project_search_index_jobs(locked_at) WHERE status='processing';
-- Current documents remain canonical. The old index refresher reconstructs
-- missing work from current sources after downgrade; job history is not restored.
-- +goose StatementBegin
CREATE FUNCTION schedule_new_project_metadata() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO project_sync_state(project_id) VALUES(NEW.id) ON CONFLICT DO NOTHING;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION schedule_new_project_readme() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO project_readme_sync_state(project_id) VALUES(NEW.id) ON CONFLICT DO NOTHING;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER projects_schedule_metadata AFTER INSERT ON projects FOR EACH ROW EXECUTE FUNCTION schedule_new_project_metadata();
CREATE TRIGGER projects_schedule_readme AFTER INSERT ON projects FOR EACH ROW EXECUTE FUNCTION schedule_new_project_readme();
DROP TABLE project_tasks;
