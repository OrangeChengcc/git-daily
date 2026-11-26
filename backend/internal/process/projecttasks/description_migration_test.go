package projecttasks

import "testing"

func TestDescriptionMergeMigrationPreservesContentAndTasks(t *testing.T) {
	ctx, pool, migrations := taskDatabase(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string) { t.Helper(); _, err := pool.Exec(ctx, q); must(err) }
	scalar := func(q string) string { t.Helper(); var v string; must(pool.QueryRow(ctx, q).Scan(&v)); return v }
	_, err := migrations.UpTo(ctx, 30)
	must(err)
	exec(`INSERT INTO projects(id,github_name,github_description,synced_at) VALUES
 ('owner/manual','manual','original GitHub description',now()),
 ('owner/empty','empty',NULL,now()),('owner/absent','absent',NULL,NULL);
 INSERT INTO project_enrichments(project_id,description) VALUES('owner/manual','人工确认的简介'),('owner/empty','');
 UPDATE project_tasks SET status='processing',lease_until=now()+interval '5 minutes',claim_token=7,claimed_seq=requested_seq WHERE project_id='owner/empty' AND task_type='description';`)
	content := scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM project_catalog p`)
	tasks := scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`)
	for range 2 {
		_, err = migrations.UpTo(ctx, 31)
		must(err)
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`) != content {
		t.Fatal("merge changed project metadata or descriptions")
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`) != tasks {
		t.Fatal("storage migration changed task state")
	}
	if scalar(`SELECT (to_regclass(current_schema()||'.project_enrichments') IS NULL)::text`) != "true" {
		t.Fatal("enrichment table still exists")
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM project_catalog p`) != content {
		t.Fatal("compatibility view changed")
	}
	if scalar(`SELECT count(*)::text FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='projects' AND column_name='description' AND is_nullable='NO' AND column_default IS NOT NULL`) != "1" {
		t.Fatal("description must default to a non-null empty value")
	}
	exec(`UPDATE projects SET description='新人工确认简介' WHERE id='owner/manual'`)
	content = scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`)
	tasks = scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`)
	_, err = migrations.DownTo(ctx, 30)
	must(err)
	if scalar(`SELECT description FROM project_enrichments WHERE project_id='owner/manual'`) != "新人工确认简介" {
		t.Fatal("downgrade lost current text")
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM project_catalog p`) != content {
		t.Fatal("downgrade changed canonical content")
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`) != tasks {
		t.Fatal("downgrade changed tasks")
	}
	_, err = migrations.UpTo(ctx, 31)
	must(err)
	if scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`) != content {
		t.Fatal("upgrade after downgrade lost content")
	}
	exec(`INSERT INTO projects(id) VALUES('owner/new')`)
	if scalar(`SELECT (description='')::text FROM projects WHERE id='owner/new'`) != "true" {
		t.Fatal("new project has no empty description default")
	}
	exec(`UPDATE projects SET synced_at=now() WHERE id='owner/new'`)
	if scalar(`SELECT status FROM project_tasks WHERE project_id='owner/new' AND task_type='description'`) != "pending" {
		t.Fatal("new metadata did not request description")
	}
}
