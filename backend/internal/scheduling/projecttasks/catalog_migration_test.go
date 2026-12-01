package projecttasks

import "testing"

func TestDropCatalogViewPreservesProjectAndTaskData(t *testing.T) {
	ctx, pool, migrations := taskDatabase(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	scalar := func(q string) string { t.Helper(); var v string; must(pool.QueryRow(ctx, q).Scan(&v)); return v }
	_, err := migrations.UpTo(ctx, 32)
	must(err)
	_, err = pool.Exec(ctx, `INSERT INTO projects(visibility,id,description,synced_at) VALUES('public','owner/catalog','保留项目简介',now())`)
	must(err)
	content := scalar(`SELECT (to_jsonb(p) - 'search_match_text')::text FROM projects p`)
	// input_hash is introduced by a later migration and is intentionally NULL
	// for this fixture; compare task state that existed before that additive
	// column.
	tasks := scalar(`SELECT jsonb_agg(to_jsonb(t) - 'input_hash' ORDER BY task_type)::text FROM project_tasks t`)
	for range 2 {
		_, err = migrations.Up(ctx)
		must(err)
	}
	if scalar(`SELECT (to_regclass(current_schema()||'.project_catalog') IS NULL)::text`) != "true" {
		t.Fatal("compatibility view still exists")
	}
	if scalar(`SELECT (to_jsonb(p) - 'search_match_text')::text FROM projects p`) != content || scalar(`SELECT jsonb_agg(to_jsonb(t) - 'input_hash' ORDER BY task_type)::text FROM project_tasks t`) != tasks {
		t.Fatal("dropping view changed business data")
	}
	_, err = migrations.DownTo(ctx, 32)
	must(err)
	if scalar(`SELECT (to_jsonb(p) - 'search_match_text')::text FROM project_catalog p`) != content {
		t.Fatal("downgrade did not restore compatible view")
	}
	_, err = migrations.Up(ctx)
	must(err)
	if scalar(`SELECT (to_regclass(current_schema()||'.project_catalog') IS NULL)::text`) != "true" {
		t.Fatal("upgrade after downgrade did not remove view")
	}
}
