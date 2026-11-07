package projecttasks

import "testing"

func TestSearchDescriptionMigrationPreservesDataAndSeparatesTriggers(t *testing.T) {
	ctx, pool, migrations := taskDatabase(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string) { t.Helper(); _, err := pool.Exec(ctx, q); must(err) }
	scalar := func(q string) string { t.Helper(); var v string; must(pool.QueryRow(ctx, q).Scan(&v)); return v }
	_, err := migrations.UpTo(ctx, 33)
	must(err)
	exec(`INSERT INTO projects(id,github_name,github_description,description,synced_at)
 VALUES('owner/source','source','GitHub original','原有中文简介',now());
 INSERT INTO project_search_documents(project_id,search_text,content_hash,embedding_model,pipeline_version)
 VALUES('owner/source','Repository: owner/source',repeat('a',64),'Qwen/Qwen3-Embedding-4B','qwen3-search-v2');
 UPDATE project_tasks SET status='processing',lease_until=now()+interval '5 minutes',claim_token=7,claimed_seq=requested_seq WHERE project_id='owner/source' AND task_type='search';`)
	projects := scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`)
	documents := scalar(`SELECT jsonb_agg(to_jsonb(d) ORDER BY project_id)::text FROM project_search_documents d`)
	tasks := scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`)
	for range 2 {
		_, err = migrations.UpTo(ctx, 34)
		must(err)
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`) != projects ||
		scalar(`SELECT jsonb_agg(to_jsonb(d) ORDER BY project_id)::text FROM project_search_documents d`) != documents ||
		scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`) != tasks {
		t.Fatal("search migration changed project content, documents or active task leases")
	}
	seq := scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`)
	exec(`UPDATE projects SET description='更新中文简介' WHERE id='owner/source'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`) != seq {
		t.Fatal("local description requested search indexing")
	}
	exec(`UPDATE projects SET description='' WHERE id='owner/source'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`) != seq ||
		scalar(`SELECT status FROM project_tasks WHERE project_id='owner/source' AND task_type='description'`) != "pending" {
		t.Fatal("clearing description changed search or stopped description generation")
	}
	exec(`UPDATE projects SET github_description='New GitHub purpose' WHERE id='owner/source'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`) == seq {
		t.Fatal("GitHub description no longer triggers indexing")
	}
	_, err = migrations.DownTo(ctx, 33)
	must(err)
	seq = scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`)
	exec(`UPDATE projects SET description='回退后简介' WHERE id='owner/source'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`) == seq {
		t.Fatal("rollback did not restore the old indexing trigger")
	}
	_, err = migrations.UpTo(ctx, 34)
	must(err)
	seq = scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`)
	exec(`UPDATE projects SET description='重新升级简介' WHERE id='owner/source'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/source' AND task_type='search'`) != seq {
		t.Fatal("re-upgrade did not separate description and search")
	}
}
