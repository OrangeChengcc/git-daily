package projecttasks

import "testing"

func TestDailySearchMigrationPreservesDataAndStopsContentEnqueue(t *testing.T) {
	ctx, pool, migrations := taskDatabase(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string) { t.Helper(); _, err := pool.Exec(ctx, query); must(err) }
	scalar := func(query string) string {
		t.Helper()
		var value string
		must(pool.QueryRow(ctx, query).Scan(&value))
		return value
	}
	_, err := migrations.UpTo(ctx, 34)
	must(err)
	exec(`INSERT INTO projects(id,github_name,github_description,description,synced_at)
 VALUES('owner/kept','kept','Original purpose','已有中文简介',now());
 INSERT INTO project_search_documents(project_id,search_text,content_hash,embedding_model,pipeline_version)
 VALUES('owner/kept','Repository: owner/kept',repeat('a',64),'Qwen/Qwen3-Embedding-4B','qwen3-search-v3');
 UPDATE project_tasks SET status='processing',lease_until=now()+interval '5 minutes',claim_token=7,claimed_seq=requested_seq
 WHERE project_id='owner/kept' AND task_type='search';`)
	projects := scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`)
	documents := scalar(`SELECT jsonb_agg(to_jsonb(d) ORDER BY project_id)::text FROM project_search_documents d`)
	tasks := scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`)
	for range 2 {
		_, err = migrations.UpTo(ctx, 35)
		must(err)
	}
	if projects != scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`) ||
		documents != scalar(`SELECT jsonb_agg(to_jsonb(d) ORDER BY project_id)::text FROM project_search_documents d`) ||
		tasks != scalar(`SELECT jsonb_agg(to_jsonb(t) ORDER BY project_id,task_type)::text FROM project_tasks t`) {
		t.Fatal("migration changed content, documents or task leases")
	}
	exec(`INSERT INTO projects(id,github_name,github_description,synced_at) VALUES('owner/new','new','New purpose',now())`)
	if scalar(`SELECT count(*)::text FROM project_tasks WHERE project_id='owner/new'`) != "4" ||
		scalar(`SELECT count(*)::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search' AND next_run_at IS NOT NULL`) != "0" {
		t.Fatal("new project did not wait for the daily scan")
	}
	seq := scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`)
	for _, query := range []string{
		`UPDATE projects SET github_description='Updated purpose',topics=ARRAY['browser'],language='Go' WHERE id='owner/new'`,
		`INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 VALUES('owner/new','https://example.com/README.md',repeat('a',64),'hello',5,now())`,
		`UPDATE project_readmes SET content='latest',content_hash=repeat('b',64),content_bytes=6 WHERE project_id='owner/new'`,
		`UPDATE project_tasks SET last_result='missing' WHERE project_id='owner/new' AND task_type='readme'`,
		`DELETE FROM project_readmes WHERE project_id='owner/new'`,
		`UPDATE projects SET description='新中文简介' WHERE id='owner/new'`,
	} {
		exec(query)
		if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`) != seq {
			t.Fatal("content change enqueued search", query)
		}
	}
	exec(`UPDATE projects SET description='' WHERE id='owner/new'`)
	if scalar(`SELECT status FROM project_tasks WHERE project_id='owner/new' AND task_type='description'`) != "pending" {
		t.Fatal("daily search migration changed description generation")
	}
	// Exclusion must invalidate work without requesting new embeddings.
	exec(`UPDATE projects SET disabled=true WHERE id='owner/kept'`)
	if scalar(`SELECT status FROM project_tasks WHERE project_id='owner/kept' AND task_type='search'`) != "skipped" ||
		scalar(`SELECT claim_token::text FROM project_tasks WHERE project_id='owner/kept' AND task_type='search'`) != "8" {
		t.Fatal("exclusion retained an active search lease")
	}
	_, err = migrations.DownTo(ctx, 34)
	must(err)
	exec(`UPDATE projects SET github_description='Rollback purpose' WHERE id='owner/new'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`) == seq {
		t.Fatal("rollback did not restore project search triggers")
	}
	seq = scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`)
	exec(`INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 VALUES('owner/new','https://example.com/README.md',repeat('a',64),'hello',5,now())`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`) == seq {
		t.Fatal("rollback did not restore README search triggers")
	}
	_, err = migrations.UpTo(ctx, 35)
	must(err)
	seq = scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`)
	exec(`UPDATE project_readmes SET content='again',content_hash=repeat('c',64) WHERE project_id='owner/new'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`) != seq {
		t.Fatal("re-upgrade did not stop README enqueue")
	}
}
